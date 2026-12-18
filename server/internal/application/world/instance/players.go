package instance

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"finga/internal/application/world/mobs"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	"finga/internal/model/sim"
	model "finga/internal/model/world"
	"finga/pkg/transient"
)

// A gap up to inputHold holds the player still, and each tick of it earns a credit, up to inputHold's worth. A queue deeper than inputKeep runs its two oldest inputs in one tick, each spending a credit, so the burst a stutter leaves is caught up in order and none the client predicted is dropped. With no credit, a queue past inputCap is a broken or cheating client's, and is cut to its newest inputKeep.
const (
	inputKeep = 100 * time.Millisecond
	inputCap  = time.Second
	inputHold = 250 * time.Millisecond
)

// inputTicks are the input limits in the map's ticks.
type inputTicks struct {
	keep, cap, hold int
}

func inputTicksAt(interval time.Duration) inputTicks {
	n := func(d time.Duration) int { return int(model.TicksIn(d, interval)) }
	return inputTicks{keep: n(inputKeep), cap: n(inputCap), hold: n(inputHold)}
}

type player struct {
	model.Player
	// arenaBar is the bar a match's player fights with once their build is worn, a skill's key on it; nil, refusing nothing, before and elsewhere.
	arenaBar []string
	sink     Sink
	state    sim.State
	number   uint32      // its number on the map, which a step names it by
	sent     *sentPlayer // the baseline of its steps: the view last sent
	held     sim.Input
	view     uint32     // the held input's
	pending  []inputMsg // unapplied inputs, by sequence number
	lastSeq  uint32
	starved  int // ticks in a row with no queued input
	credit   int // ticks the world held it still for want of input, up to the hold: each lets a deep queue run an extra input
	moved    bool
	waiting  bool   // a step of motion alone is held back to its tick, so the player is stepped again whether or not it moved
	joined   bool   // new to the next frame: joined, or rejoined, since the last
	framed   bool   // a frame has carried them, so the others hold them until a cut takes them off
	slot     uint64 // checkpointed on the ticks equal to it mod ticksPer

	class         gamedata.Class
	derived       progression.Derived
	attackQueued  bool
	attackAim     float32         // the queued attack's
	attackTarget  model.EntityRef // the queued attack's lock, zero for none
	aim           float32         // the yaw the latest action started aimed along
	action        action
	windUps       []windUp // hits still to land
	invulnUntil   uint64   // shown: a hit's blink
	nextHit       uint64   // a mob's attack hits again from this tick, after a hit or MISS
	moveMark      *moveMark
	sprintEnds    []uint32     // ascending: an attack or skill pressed after each input, which ends the sprint's count from the first stepped past it
	flightEnds    []uint32     // likewise a skill pressed, which ends the flight
	climbEnds     []uint32     // likewise an attack or a skill pressed, which lets go of a climb
	attackMarks   []attackMark // ascending by input: an attack pressed after each, which the body stepped to it answers: a plunge if it is flying there, else a basic attack
	dodgeFrom     uint64       // a skill's dodge runs from this tick until dodgeUntil
	dodgeUntil    uint64
	dodged        bool // a mob's attack has passed through a dodge, the latest in the frame acking dodgedSeq
	dodgedSeq     uint32
	blockFrom     uint64 // a block skill's guard runs from this tick until blockUntil
	blockUntil    uint64
	blockX        float64 // the way the guard faces: its aim at the press
	blockZ        float64
	blockGave     bool // this use's first blocked attack has given its energy
	blocked       bool // a block has stopped a mob's attack, the latest in the frame acking blockedSeq
	blockedSeq    uint32
	hitSeqs       map[string]uint64 // the input each skill's latest hit falls in, as its user's client counts from the press
	dead          bool
	deadUntil     uint64
	changed       bool                         // HP, level, death or aim changed this tick
	private       []any                        // events for this player only
	itemCalls     int                          // equips, unequips, hand-ins and potions in flight, which keep the player on this map
	handingIn     map[string]bool              // quests whose hand-in is in flight
	promoting     bool                         // a promotion's gift is in flight
	paying        bool                         // a stat reset's charge is in flight
	looking       int                          // looks in flight, which a promotion waits out: each was checked against the class it had
	questChanges  map[string]model.QuestChange // this tick's, told at its end
	toldHP        int                          // the HP and max HP the party last heard
	toldMaxHP     int
	toldAt        uint64            // the tick the party last heard of them
	hpCarry       int               // regen's fractions, in thousandths of a point
	toldEnergy    int               // the energy the client last heard, as of its ack; -1 until the first frame
	spentAhead    []energySpend     // spends for presses past lastSeq, which the client still takes off itself
	skillReady    map[string]uint64 // the tick each skill's cooldown ends
	waitingCast   *skillMsg         // a skill use waiting for its action's start
	channel       *channel          // a teleport under way
	trade         *tradeRun         // the trade it is in, invited or open
	explore       *exploring        // what it has uncovered of this place, on a place below
	buffs         map[string]buff   // by skill
	statuses      model.Statuses
	combatUntil   uint64         // in combat before this tick: combat's length after the latest Damage naming the player
	toMatch       *toMatchMsg    // a hand-off to a match waiting for the item calls in flight
	portalWaiting []chan<- error // the answers of portal presses waiting for the item calls in flight
	presses       []held         // presses waiting for the input they came during
	bot           *bot           // a match's bot's, which presses its keys; nil for a player
	area          int            // the index in the region's Areas the player stood in as the latest tick ended; -1 off a region
}

func (i *Instance) add(j *joinMsg) {
	if !i.mode().admit(i, j) {
		j.done <- kernel.ErrPvpNotInMatch // a fighter there already keeps their place
		return
	}
	if _, dup := i.players[j.player.ID]; dup {
		i.remove(j.player.ID) // a stale presence; the new connection wins
	}
	class, ok := i.data.Class(j.player.Class)
	if !ok {
		j.done <- kernel.ErrClassUnavailable
		return
	}
	if j.player.Quests == nil {
		j.player.Quests = model.Quests{}
	}
	if j.player.Waypoints == nil {
		j.player.Waypoints = model.Waypoints{}
	}
	p := &player{
		Player: j.player,
		sink:   j.sink,
		state:  i.standing(j.player.X, j.player.Y, j.player.Z, j.player.Yaw),
		joined: true,
		slot:   i.nextSlot,
		number: i.nextNumber(),
		class:  class,

		toldEnergy: -1,
		hitSeqs:    map[string]uint64{},
	}
	i.startTimers(p, i.now)
	p.derived = i.derive(p)
	p.HP = min(p.HP, p.derived.MaxHP)
	p.Energy = min(max(p.Energy, 0), i.data.Energy().Max)
	i.nextSlot = (i.nextSlot + 1) % i.ticksPer // players joining together save on different ticks
	i.players[p.ID] = p
	i.order = append(i.order, p.ID)
	i.count.Add(1)
	p.area = i.m.AreaAt(p.state.X, p.state.Z)
	snap := model.Snapshot{
		MapID:   i.m.ID,
		Channel: i.channel,
		Area:    i.areaID(p.area),
		Pouches: i.ground.Views(j.player.ID),
	}
	i.watchFrom(p, &snap)
	own := i.view(p)
	snap.Own = &own
	snap.FieldBoss, snap.FieldBossGone = i.bossState(p)
	if !j.sink.Send(i.tick, Starting{Msg: i.deps.Push.Snapshot(snap)}) {
		i.remove(p.ID)
		j.done <- ErrSinkClosed
		return
	}
	i.mode().joined(i, p)
	i.tellParty(p, i.m.ID, i.channel) // a join is a map change, and gives the party the member as the world has them
	i.startExploring(p)
	for _, h := range p.HandedIn {
		if i.handedIn(p, h) {
			i.log.Info(
				"a hand-in the world missed finished at the join",
				"character_id",
				p.ID,
				"quest_id",
				h.Quest,
				"completion",
				h.Completion,
			)
		}
	}
	p.HandedIn = nil
	if w := p.ResetPaid; w != nil {
		i.applyPaidReset(p, *w)
		i.log.Info("a reset the world missed the reply of was applied at the join", "character_id", p.ID)
		p.ResetPaid = nil
	}
	j.done <- nil
}

// energySpend is the energy a skill spent, for a press made during input seq.
type energySpend struct {
	seq  uint32
	cost int
}

// spendAhead keeps a spend for a press during or past the last input stepped; spends for the same input add up, so a client's seqs can't grow the list.
func (p *player) spendAhead(seq uint32, cost int) {
	if seq < p.lastSeq {
		return
	}
	if k := slices.IndexFunc(p.spentAhead, func(s energySpend) bool { return s.seq == seq }); k >= 0 {
		p.spentAhead[k].cost += cost
		return
	}
	p.spentAhead = append(p.spentAhead, energySpend{seq: seq, cost: cost})
}

// energyAsOfAck is the energy as of the last input applied, as the client counts it. A press counts from the input after the one it came during: the world may take it in after that input steps, but the server posts no later input until the press is answered. So a spend for a press during or past the last input is added back, and a skill pressed before it and still waiting for its turn is taken off.
func (p *player) energyAsOfAck() int {
	p.spentAhead = slices.DeleteFunc(p.spentAhead, func(s energySpend) bool { return s.seq < p.lastSeq })
	e := p.Energy
	for _, s := range p.spentAhead {
		e += s.cost
	}
	if w := p.waitingCast; w != nil && w.seq < p.lastSeq {
		e -= w.cost
	}
	return max(e, 0)
}

func (i *Instance) remove(id kernel.CharacterID) {
	p, ok := i.players[id]
	if !ok {
		return
	}
	i.checkpoint(p)
	body := *p
	i.detach(id)
	i.mode().left(i, id, &body)
}

// detach drops a player without a checkpoint; the caller has saved one. A skill use still waiting for its turn, and a hand-off to a match waiting for an item call, hear it won't go.
func (i *Instance) detach(id kernel.CharacterID) {
	p := i.players[id]
	for _, done := range p.portalWaiting {
		done <- fmt.Errorf("%w: the character left the map before its portal press settled", transient.ErrUnavailable)
	}
	for _, h := range p.presses {
		h.drop(fmt.Errorf("%w: the character left the map before its press's turn", transient.ErrUnavailable))
	}
	if m := p.waitingCast; m != nil {
		m.done <- fmt.Errorf("%w: the character left the map before its skill's turn", transient.ErrUnavailable)
	}
	if m := p.toMatch; m != nil {
		p.toMatch = nil
		m.done <- fmt.Errorf("%w: the character left the map before the match took them", transient.ErrUnavailable)
	}
	delete(i.players, id)
	i.order = slices.DeleteFunc(i.order, func(x kernel.CharacterID) bool { return x == id })
	i.count.Add(-1)
	i.interest.leave(id, p.framed)
	i.arena.DropBy(id) // their damage over time ends with them
}

// pressed ends p's sprint's count from the first input past the newest the world has had, as the client ends it from the first it sends after the press (large-regions.md section 7). Each press keeps its own end, as a second can come before the first's is stepped.
func (p *player) pressed() {
	p.sprintEnds = p.mark(p.sprintEnds)
	p.climbEnds = p.mark(p.climbEnds)
}

// pressedSkill is a skill's press: it ends the flight from the same input as the sprint's count.
func (p *player) pressedSkill() {
	p.pressed()
	p.flightEnds = p.mark(p.flightEnds)
}

// attackMark is an attack pressed after input after, with its aim and lock: the input past it decides what it is, as the client decides it on the body it predicts there.
type attackMark struct {
	after  uint32
	aim    float32
	target model.EntityRef
}

// answerAttacks settles the attack marks due: those before the input being stepped, and with settled, those after the one just stepped too. The body flying then dives; any other swings.
func (p *player) answerAttacks(moves sim.Params, settled bool) {
	for len(p.attackMarks) > 0 && (p.attackMarks[0].after < p.lastSeq || settled && p.attackMarks[0].after == p.lastSeq) {
		m := p.attackMarks[0]
		p.attackMarks = p.attackMarks[1:]
		switch {
		case p.state.Plunging: // a dive is the action: no attack answers it
		case p.state.Flying:
			p.state = sim.Plunge(p.state, moves)
		default:
			p.attackQueued, p.attackAim, p.attackTarget = true, m.aim, m.target
		}
	}
}

// pressedAttack is an attack's press: the sprint's count ends from the same input, and the body stepped to it dives if it is flying there, else swings. With no input waiting, that body is the one now, so a swing is queued at once, as it always was.
func (p *player) pressedAttack(aim float32, target model.EntityRef) {
	p.pressed()
	if p.state.Plunging { // a dive is the action: no attack answers it
		return
	}
	if len(p.pending) == 0 && !p.state.Flying {
		p.attackQueued, p.attackAim, p.attackTarget = true, aim, target
		return
	}
	m := attackMark{after: p.after(), aim: aim, target: target}
	at, _ := slices.BinarySearchFunc(
		p.attackMarks,
		m.after,
		func(k attackMark, after uint32) int { return cmp.Compare(k.after, after) },
	)
	for at < len(p.attackMarks) && p.attackMarks[at].after == m.after {
		at++ // presses on one input keep their order
	}
	p.attackMarks = slices.Insert(p.attackMarks, at, m)
}

// after is the newest input the world has had, which a press just now comes after.
func (p *player) after() uint32 {
	if n := len(p.pending); n > 0 {
		return p.pending[n-1].seq
	}
	return p.lastSeq
}

// mark is marks with the input after the newest the world has had added.
func (p *player) mark(marks []uint32) []uint32 {
	after := p.after()
	if at, dup := slices.BinarySearch(marks, after); !dup {
		marks = slices.Insert(marks, at, after)
	}
	return marks
}

// passed drops the marks before seq, the input being stepped, and says whether there were any.
func passed(marks []uint32, seq uint32) ([]uint32, bool) {
	n, _ := slices.BinarySearch(marks, seq)
	return slices.Delete(marks, 0, n), n > 0
}

func enqueueInput(q []inputMsg, in inputMsg, lastSeq uint32) []inputMsg {
	if in.seq <= lastSeq {
		return q
	}
	at, dup := slices.BinarySearchFunc(q, in.seq, func(m inputMsg, seq uint32) int { return int(m.seq) - int(seq) })
	if dup {
		return q
	}
	return slices.Insert(q, at, in)
}

// cut drops all but the newest keep of a queue past cap, which no credit is catching up.
func (t inputTicks) cut(q []inputMsg, credit int) []inputMsg {
	if len(q) > t.cap && credit == 0 {
		return slices.Delete(q, 0, len(q)-t.keep)
	}
	return q
}

// simulate applies one queued input per player per tick, two while a deep queue has credit; a short gap holds still to match the client's prediction.
func (i *Instance) simulate() (changed []kernel.CharacterID) {
	for _, id := range i.order {
		p := i.players[id]
		if p.invulnUntil == i.tick || p.dodgeUntil > 0 && (p.dodgeFrom == i.tick || p.dodgeUntil == i.tick) {
			p.changed = true // the Delta carries the invulnerability's end and the dodge's edges
		}
		p.pending = i.inputs.cut(p.pending, p.credit)
		i.restrain(p, i.tick)
		before := p.state
		runs := 1
		if len(p.pending) > i.inputs.keep && p.credit > 0 {
			runs, p.credit = 2, p.credit-1
		}
		for range runs {
			i.stepInput(p)
		}
		if len(p.pending) == 0 && len(p.attackMarks) > 0 {
			p.answerAttacks(
				i.movement(p),
				true,
			) // no input is waiting to carry them, so the body as it stands is the one they come after
		}
		p.moved = before != p.state
		if p.moved || p.joined {
			changed = append(changed, id)
		}
	}
	i.part()
	return changed
}

// stepInput steps p by its next queued input, or holds it still for want of one.
func (i *Instance) stepInput(p *player) {
	hold := false
	if len(p.pending) > 0 {
		next := p.pending[0]
		p.held, p.view = next.in, next.view
		p.lastSeq = next.seq
		p.pending = slices.Delete(p.pending, 0, 1)
		p.starved = 0
		i.movedDuring(p, next.seq, next.in)
	} else {
		p.starved++
		if hold = p.starved <= i.inputs.hold; hold {
			p.credit = min(p.credit+1, i.inputs.hold)
		} else {
			i.movedOn(p) // the held keys step on, the player moving in the channel
		}
	}
	if p.dead || hold {
		return
	}
	moves := i.movement(p)
	g := i.geometry(p).Blocking(i.blockersFor(p))
	var ended, ends bool
	if p.sprintEnds, ended = passed(p.sprintEnds, p.lastSeq); ended {
		p.state = sim.EndSprint(p.state)
	}
	if p.flightEnds, ends = passed(p.flightEnds, p.lastSeq); ends {
		p.state = sim.EndFlight(p.state)
	}
	if p.climbEnds, ends = passed(p.climbEnds, p.lastSeq); ends {
		p.state = sim.EndClimb(p.state)
	}
	p.answerAttacks(moves, false)
	plunging := p.state.Plunging
	if m := p.moveMark; m != nil && m.after < p.lastSeq {
		p.moveMark = nil
		if m.breaks { // from the press's next input, as its client predicts it; the hold's end sends the frame
			p.statuses.EndHard(i.tick)
			p.state.Held = 0
		}
		if m.kind != "" && p.state.Held == 0 { // a held body starts no move
			if m.lock != 0 {
				if b, ok := i.arena.BodyAt(i.seen(p.view), m.lock); ok {
					m.way = behind(
						p.state,
						b,
						moves.Radius,
						m.reach,
						m.way,
					) // where the frame g holds has it, however the client's drawn one lagged
				}
			}
			p.state = m.start(p.state, g, moves)
		}
	}
	for range i.subSteps {
		p.state = sim.Step(p.state, p.held, g, moves)
	}
	if plunging && !p.state.Plunging && p.state.OnGround {
		i.plunged(p)
	}
	if i.fellOut(p.state) {
		i.rescue(p)
	}
}

// seen bounds an input's view to the frames kept, so a made-up one can't slip past a mob.
func (i *Instance) seen(view uint32) uint64 {
	if i.tick == 0 {
		return 0
	}
	return min(max(uint64(view), i.tick-min(i.tick, mobs.History)), i.tick-1)
}

// living are the players alive on the map, whom mobs stop at and attack.
func (i *Instance) living() []mobs.Body {
	bodies := make([]mobs.Body, 0, len(i.order))
	for _, id := range i.order {
		if p := i.players[id]; !p.dead {
			bodies = append(bodies, mobs.Body{ID: p.ID, Body: i.bodyOf(p)})
		}
	}
	return bodies
}

// seqAhead is how far past the newest input received a press may say it came: its input comes by another call and may land a moment after it.
const seqAhead = 2

// pressedDuring holds the client's seq for a press between the last input stepped and just past the newest received, so a made-up one can't put off what waits on it.
func (p *player) pressedDuring(seq uint32) uint32 {
	newest := p.lastSeq
	if n := len(p.pending); n > 0 {
		newest = p.pending[n-1].seq
	}
	return min(max(seq, p.lastSeq), newest+seqAhead)
}

// aimAt turns the player's view to an action's aim, telling the map when it turned.
func (p *player) aimAt(yaw float32) {
	if p.aim != yaw {
		p.aim, p.changed = yaw, true
	}
}

// nextNumber is a player's number on the map, never given twice on it, so a step can't name a player who left.
func (i *Instance) nextNumber() uint32 {
	i.numbers++
	return i.numbers
}

func (i *Instance) view(p *player) model.PlayerView {
	return model.PlayerView{
		ID:                p.ID,
		Slot:              p.number,
		Name:              p.Name,
		Class:             p.Class,
		Level:             p.Level,
		HP:                p.HP,
		MaxHP:             p.derived.MaxHP,
		Dead:              p.dead,
		Invulnerable:      p.invulnUntil > i.tick,
		Dodging:           p.dodging(i.tick),
		Shield:            p.shield(),
		State:             p.state,
		Aim:               p.aim,
		Statuses:          p.statuses.Shown(),
		Team:              i.side(p.ID),
		Bot:               p.bot != nil,
		Look:              p.Look,
		WeaponEnhancement: i.weaponLevel(p),
	}
}

// weaponLevel is the enhancement level of the weapon the player wears, which others draw the glow of. In a match it is the weapon they wear outside it: the kit's stats ignore the level, while the look still shows it.
func (i *Instance) weaponLevel(p *player) int {
	worn := p.Worn
	if p.Back != nil {
		worn = p.Back.Player.Worn
	}
	for _, w := range worn.Items {
		if it, ok := i.data.Item(w.Template); ok && it.Slot == gamedata.Weapon {
			return w.Enhancement
		}
	}
	return 0
}

// checkpoint never blocks: saves keeps each character's newest checkpoint until it is saved.
func (i *Instance) checkpoint(p *player) { i.checkpointOn(p, i.m.ID) }

func (i *Instance) checkpointOn(p *player, mapID string) {
	if p.bot != nil {
		return // a bot has no row
	}
	if b := p.Back; b != nil { // in a match, where they go back to
		c := b.Player
		i.saves.Put(
			model.Checkpoint{
				ID:        c.ID,
				Class:     c.Class,
				MapID:     b.MapID,
				X:         c.X,
				Y:         c.Y,
				Z:         c.Z,
				Yaw:       c.Yaw,
				HP:        c.HP,
				Energy:    c.Energy,
				Level:     c.Level,
				Exp:       c.Exp,
				Points:    c.Points,
				Skills:    c.Skills.Clone(),
				Quests:    c.Quests.Clone(),
				Timers:    c.Timers.Clone(),
				Waypoints: c.Waypoints.Clone(),
			},
		)
		return
	}
	cp := model.Checkpoint{
		Explored:  i.exploredSave(p),
		ID:        p.ID,
		Class:     p.Class,
		MapID:     mapID,
		X:         p.state.X,
		Y:         p.state.Y,
		Z:         p.state.Z,
		Yaw:       facing(p.state),
		HP:        p.HP,
		Energy:    p.Energy,
		Level:     p.Level,
		Exp:       p.Exp,
		Points:    p.Points,
		Skills:    p.Skills.Clone(),
		Quests:    p.Quests.Clone(),
		Timers:    i.timersOf(p, i.now),
		Waypoints: p.Waypoints.Clone(),
	}
	if p.dead { // the respawn it is owed, where it would get up; the death penalty is already taken
		up, yaw := i.data.GetUp(i.m, p.state.X, p.state.Z)
		at := standOn(i.m, i.params, up.X, 0, up.Z, float32(yaw))
		cp.MapID, cp.X, cp.Y, cp.Z, cp.Yaw, cp.HP = i.m.ID, at.X, at.Y, at.Z, float32(yaw), RespawnHP(p.derived.MaxHP)
	}
	i.saves.Put(cp)
}

// held is a press that reads where the player stands, kept until the input it came during has been applied, as the client was where that input left it when it pressed.
type held struct {
	seq  uint32
	due  uint64 // the tick it is judged anyway, if that input never comes
	run  func()
	drop func(error) // answers the press when the player leaves first
}

// atSeq runs a press by id, which came during input seq: at once when that input has been applied or seq is none, else once it is, or pressWait on. The press is judged by where the player stood after it, as a skill's move is held to its seq. A seq past what the client can have sent is held to just past the newest received.
func (i *Instance) atSeq(id kernel.CharacterID, seq uint32, run func(), drop func(error)) {
	p, ok := i.players[id]
	if !ok || seq == 0 {
		run()
		return
	}
	if seq = p.pressedDuring(seq); seq <= p.lastSeq {
		run()
		return
	}
	p.presses = append(p.presses, held{seq: seq, due: i.tick + i.ticksFor(pressWait), run: run, drop: drop})
}

// pressWait is how long a press waits for its input before it is judged where the player stands.
const pressWait = time.Second

// releasePresses judges the presses whose input this tick applied, or whose wait is up, in the order they came.
func (i *Instance) releasePresses() {
	for _, id := range slices.Clone(i.order) {
		p, ok := i.players[id]
		if !ok || len(p.presses) == 0 {
			continue
		}
		var ready, waiting []held
		for _, h := range p.presses {
			if h.seq <= p.lastSeq || i.tick >= h.due {
				ready = append(ready, h)
			} else {
				waiting = append(waiting, h)
			}
		}
		p.presses = waiting
		for _, h := range ready {
			h.run()
		}
	}
}

// pressPortal judges the portal press of id and answers it on done: nothing in a match, where there are no portals; one that has to wait for an item call in flight is answered once it is judged then.
func (i *Instance) pressPortal(id kernel.CharacterID, done chan<- error) {
	p, ok := i.players[id]
	switch {
	case !ok:
		done <- fmt.Errorf("%w: the character is not on this map", transient.ErrUnavailable)
		return
	case !i.mode().allows(canPortal):
		done <- nil
		return
	}
	if err := i.enterPortal(p); !errors.Is(err, errPortalHeld) {
		done <- err
		return
	}
	p.portalWaiting = append(p.portalWaiting, done)
}

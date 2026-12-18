// Package instance runs one map as an actor: its inbox, its tick, its players, and the mobs and drops among them.
package instance

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"slices"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/trace"

	"finga/internal/application/world/holds"
	"finga/internal/application/world/itemcalls"
	"finga/internal/application/world/loot"
	"finga/internal/application/world/mobs"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/sim"
	model "finga/internal/model/world"
	"finga/pkg/tick"
)

const (
	drainLimit = 1024 // inbox messages handled per tick; the rest wait
	inboxSize  = 4096
)

// Tuning is how often a map ticks and checkpoints its players, and how many drops one grant call may carry.
type Tuning struct {
	TickInterval       time.Duration
	CheckpointInterval time.Duration
	BatchMax           int
}

// Services are what every map of a World calls; all are required.
type Services struct {
	NewRoll   func() model.Roll // each map's random source, used only on its tick goroutine
	Now       func() time.Time  // the wall clock, read once at the start of each tick
	Observer  TickObserver
	Parties   Parties
	Items     loot.Items
	Batches   loot.Observer
	Equipment Equipment
	HandIns   HandIns
	Wallet    Wallet
	Gifts     Gifts
	Feats     Feats
	Looks     Looks
	Potions   Potions
	Shopping  Shopping
	Trading   Trading
	Holds     *holds.Holds // the items open trades hold; nil holds none
	Notify    Notifier     // tells a player on another map of a sale of their listing; nil tells no one
	ItemCalls *itemcalls.Pool
	Push      Push                 // what a raised event is sent as
	Traces    trace.TracerProvider // starts each grant call's trace
}

// Deps are one map's: the map, where its checkpoints go and who takes its players to other maps, with the shared services; all are required.
type Deps struct {
	Services
	Map     *gamedata.Map
	Data    *gamedata.Data
	Saves   Checkpoints
	Mover   Mover
	Logger  *slog.Logger // the map's log: for the tick, such as a rescued fall, and for work off it with no one else to tell, such as a grant call
	Match   *Match       // a match's instance has one; a world map's is nil
	Channel int          // a region's channel number, from 1; 0 on any other map
}

// Instance is one map's actor; only its tick goroutine touches its state.
type Instance struct {
	m        *gamedata.Map
	data     *gamedata.Data
	params   sim.Params
	lowest   float64 // the map's lowest ground, which a fall out of the map is measured from
	subSteps int     // sim steps per tick
	inputs   inputTicks
	epoch    uint64 // the party stream's subscription the players were last told to
	tuning   Tuning
	deps     Services
	log      *slog.Logger
	mover    Mover
	inbox    chan message
	stopped  chan struct{} // closed once Run has returned: nothing drains the inbox
	cancel   context.CancelFunc
	ended    atomic.Bool // the instance closed itself, as a match does at its end
	channel  int
	count    atomic.Int32 // players on it, for the World's channel picks
	match    *match       // nil on a world map
	saves    Checkpoints
	arena    *mobs.Arena
	ground   *loot.Ground
	interest *interest
	roll     model.Roll // the map's random source, which equipment rewards roll from as drops do

	tick     uint64
	now      time.Time // the wall clock as of the tick's start, which every timer and stamp of the tick reads
	foes     foes      // each tick's fighters' bodies, for the ticks an input's view may name
	players  map[kernel.CharacterID]*player
	order    []kernel.CharacterID // join order, so iteration is deterministic
	ticksPer uint64               // ticks between a player's checkpoints
	nextSlot uint64               // the sweep tick, mod ticksPer, the next player to join gets
	numbers  uint32               // the last number a player was given on this map, for the steps that name them
	mobSent  map[uint64]sentMob   // each mob's baseline for its steps: the view last sent, and its place and yaw in whole units

	bosses      *bosses      // the map's field bosses, up or beaten
	trading     *trading     // the trades between this map's players
	exploration *exploration // a place below's exploration grid, if any
	components  []component  // the map's features, in the order they run in a tick
	// stones is, by interest cell, the waypoints whose finding circle reaches into it; nil on a map without any.
	stones [][]int

	events []any      // map-wide events of the current tick: casts, and the events not yet pushed
	later  []any      // events raised after a tick's were sent, which open the next tick's
	casts  []skillMsg // this tick's skill uses, resolved after movement
}

// message is what the tick drains from the inbox, and applies to the map itself, behind its own guards: refused in a match, held until the press's input, or away from the map.
//
//sumtype:decl
type message interface{ apply(i *Instance) }

type (
	joinMsg struct {
		player model.Player
		sink   Sink
		done   chan error
	}
	leaveMsg struct {
		id   kernel.CharacterID
		conn string // empty: any
		done chan struct{}
	}
	inputMsg struct {
		id   kernel.CharacterID
		seq  uint32
		in   sim.Input
		view uint32 // the tick of the mobs the client drew, which it predicted against
	}
	attackMsg struct {
		id     kernel.CharacterID
		aim    float32
		target model.EntityRef
	}
	settleMsg struct{ result loot.Result }
	// portalMsg asks to take the portal the player stands in, for the press the client made during input seq; done hears whether there was one.
	portalMsg struct {
		id   kernel.CharacterID
		seq  uint32
		done chan error
	}
	// equipMsg asks to equip or unequip, whichever is set; done hears the outcome once it applies.
	equipMsg struct {
		id      kernel.CharacterID
		conn    string
		equip   *model.EquipCall
		unequip *model.UnequipCall
		enhance *model.EnhanceCall // a forge try, at the blacksmith npc
		npc     string
		done    chan error
	}
	equippedMsg struct {
		id     kernel.CharacterID
		caller *player // the join that made the call, whose count of calls in flight it ends
		result model.Equipped
		forge  *model.Enhancing // a forge try's gold and outcome, beside what it changed
		err    error
		done   chan error
	}
	// useMsg asks to drink a potion; done hears the outcome once it applies.
	useMsg struct {
		id   kernel.CharacterID
		conn string
		call model.UseCall
		done chan error
	}
	usedMsg struct {
		id       kernel.CharacterID
		caller   *player // the join that made the call, whose count of calls in flight it ends
		call     model.UseCall
		result   model.Inventory
		replayed bool
		err      error
		done     chan error
	}
	chatMsg struct {
		from kernel.CharacterID
		name string
		text string
	}
	// bossesMsg asks how each hunting area's boss stands; done hears it on the next drain.
	bossesMsg struct{ done chan []model.AreaBoss }
	// holdMsg asks to hold a match fighter's place through conn's drop; done hears whether it's held.
	holdMsg struct {
		id   kernel.CharacterID
		conn string
		done chan bool
	}
	// rejoinMsg puts a new connection on a match fighter's body; done hears the view or why not.
	rejoinMsg struct {
		id   kernel.CharacterID
		conn string
		sink Sink
		done chan rejoined
	}
)

func (m *joinMsg) apply(i *Instance) {
	i.add(m)
}
func (m leaveMsg) apply(i *Instance) {
	if p, ok := i.players[m.id]; ok && (m.conn == "" || p.Connection == m.conn) {
		i.remove(m.id)
	}
	if m.done != nil {
		close(m.done)
	}
}
func (m inputMsg) apply(i *Instance) {
	if p, ok := i.players[m.id]; ok && !i.away(m.id) {
		p.pending = enqueueInput(p.pending, m, p.lastSeq)
	}
}
func (m attackMsg) apply(i *Instance) {
	if p, ok := i.players[m.id]; ok && !i.away(m.id) {
		p.pressedAttack(m.aim, m.target)
	}
}
func (m settleMsg) apply(i *Instance) {
	i.settle(i.ground.Settle(m.result))
}
func (m portalMsg) apply(i *Instance) {
	i.atSeq(m.id, m.seq, func() { i.pressPortal(m.id, m.done) }, func(err error) { m.done <- err })
}
func (m equipMsg) apply(i *Instance) {
	if !i.refused(m.done) {
		i.startEquip(m)
	}
}
func (m equippedMsg) apply(i *Instance) {
	i.settleEquip(m)
}
func (m chatMsg) apply(i *Instance) {
	if _, ok := i.players[m.from]; ok {
		i.everyone(i.deps.Push.Chat(model.Chat{Sender: m.from, SenderName: m.name, Text: m.text}))
	}
}
func (m useMsg) apply(i *Instance) {
	if !i.refused(m.done) {
		i.startUse(m)
	}
}
func (m bossesMsg) apply(i *Instance) {
	m.done <- i.areaBosses()
}
func (m holdMsg) apply(i *Instance) {
	m.done <- i.hold(m.id, m.conn)
}
func (m rejoinMsg) apply(i *Instance) {
	v, err := i.rejoin(m.id, m.conn, m.sink)
	m.done <- rejoined{view: v, err: err}
}
func (m usedMsg) apply(i *Instance) {
	i.settleUse(m)
}

// Errors a join can end with besides the model's.
var (
	// ErrSinkClosed is a join whose Snapshot its sink refused: the connection's stream is gone.
	ErrSinkClosed = errors.New("the sink is closed")
)

// New builds the map's actor, which Run starts.
func New(d Deps, t Tuning) *Instance {
	params := d.Data.Movement()
	roll := d.NewRoll()
	i := &Instance{
		m:        d.Map,
		data:     d.Data,
		params:   params,
		lowest:   slices.Min(d.Map.Geometry.Terrain.Heights),
		tuning:   t,
		deps:     d.Services,
		log:      d.Logger,
		mover:    d.Mover,
		saves:    d.Saves,
		subSteps: max(1, int(math.Round(t.TickInterval.Seconds()/params.Dt))),
		inputs:   inputTicksAt(t.TickInterval),
		inbox:    make(chan message, inboxSize),
		stopped:  make(chan struct{}),
		arena: mobs.NewArena(
			mobs.Deps{Map: d.Map, Data: d.Data, Roll: roll},
			mobs.Tuning{TickInterval: t.TickInterval},
		),
		players:  map[kernel.CharacterID]*player{},
		mobSent:  map[uint64]sentMob{},
		ticksPer: max(uint64(t.CheckpointInterval/t.TickInterval), 1),
		roll:     roll,
		interest: newInterest(d.Data.Interest(), d.Map.Geometry.SizeX, d.Map.Geometry.SizeZ),
		channel:  d.Channel,
	}
	if d.Match != nil {
		i.match = newMatch(*d.Match, d.Data.Pvp(), d.Map.Points, t.TickInterval, d.Now())
		i.addBots()
	}
	i.bosses = &bosses{slots: bossSlots(d.Map)}
	i.exploration = &exploration{}
	i.trading = &trading{}
	i.stones = stonesNear(d.Map.Waypoints, i.interest)
	if d.Match == nil {
		i.exploration.place = d.Map.Explore
	}
	i.components = []component{
		teleportStep{}, areasStep{}, waypointsStep{}, i.bosses, i.trading, i.exploration,
	}
	for _, s := range i.bosses.slots {
		i.raise(s) // up from the start, before anyone is here to hear it
	}
	i.ground = loot.NewGround(loot.Deps{
		MapID:     d.Map.ID,
		Items:     d.Items,
		ItemCalls: d.ItemCalls,
		Observer:  d.Batches,
		Traces:    d.Traces,
		Roll:      roll,
		Data:      d.Data,
		Rest:      i.rest,
		Collects:  i.collects,
		Logger:    d.Logger,
		Settle:    i.settled,
	}, loot.Tuning{TickInterval: t.TickInterval, BatchMax: t.BatchMax})
	return i
}

// MapID is the map the instance runs.
func (i *Instance) MapID() string { return i.m.ID }

// Channel is the region's channel the instance runs, from 1; 0 on any other map.
func (i *Instance) Channel() int { return i.channel }

// Players is how many players are on the instance, read from any goroutine.
func (i *Instance) Players() int { return int(i.count.Load()) }

// Ended reports whether the instance closed itself, as a match does once it's over, rather than stopping with the world.
func (i *Instance) Ended() bool { return i.ended.Load() }

// Run ticks until ctx is done or the instance closes itself, then checkpoints the players still on it.
func (i *Instance) Run(ctx context.Context) error {
	defer close(i.stopped)
	ctx, i.cancel = context.WithCancel(ctx)
	defer i.cancel()
	mapID := i.m.ID
	err := tick.Run(ctx, i.tuning.TickInterval, i, tick.WithObserver(func(_ uint64, took, interval time.Duration) {
		i.deps.Observer.ObserveTick(mapID, i.channel, took, interval)
	}))
	i.now = i.deps.Now() // the last tick's is stale after a pause: the saved timers count from now
	for _, id := range i.order {
		i.checkpoint(i.players[id])
	}
	return err
}

// Join adds a player, logging in or handed over by another map, and waits until its Snapshot is sent; ErrBusy when the inbox is full, ErrStopped once stopped.
func (i *Instance) Join(ctx context.Context, p model.Player, sink Sink) error {
	done := make(chan error, 1)
	if err := i.post(&joinMsg{player: p, sink: sink, done: done}); err != nil {
		return err
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-i.stopped:
		select {
		case err := <-done:
			return err
		default:
			return kernel.ErrWorldStopped
		}
	}
}

// Leave removes the player who joined through conn (empty: any); done, if set, closes once it is handled.
func (i *Instance) Leave(id kernel.CharacterID, conn string, done chan struct{}) error {
	return i.post(leaveMsg{id: id, conn: conn, done: done})
}

// Input queues held keys, with the tick of the mobs the client drew, without blocking; a dropped input is superseded by the next.
func (i *Instance) Input(id kernel.CharacterID, seq uint32, in sim.Input, view uint32) error {
	return i.post(inputMsg{id: id, seq: seq, in: in, view: view})
}

// Attack queues a basic attack aimed along a yaw, at the lock target first (zero for none); the tick enforces the cooldown.
func (i *Instance) Attack(id kernel.CharacterID, aim float32, target model.EntityRef) error {
	return i.post(attackMsg{id: id, aim: aim, target: target})
}

// EnterPortal takes the portal the character stands in, judged where the client stood when it pressed, during input seq (none: where they stand now); ErrNotAtAGate when there is none.
func (i *Instance) EnterPortal(ctx context.Context, id kernel.CharacterID, seq uint32) error {
	m := portalMsg{id: id, seq: seq, done: make(chan error, 1)}
	return i.ask(ctx, m, m.done)
}

// Chat says an already cleaned line to everyone on the map, the sender included.
func (i *Instance) Chat(from kernel.CharacterID, name, text string) error {
	return i.post(chatMsg{from: from, name: name, text: text})
}

// post queues m without blocking: ErrStopped once the map has stopped, ErrBusy when its inbox is full.
func (i *Instance) post(m message) error {
	select {
	case <-i.stopped:
		return kernel.ErrWorldStopped
	default:
	}
	select {
	case i.inbox <- m:
		return nil
	default:
		return kernel.ErrMapBusy
	}
}

// Wait waits for done, which the map closes once it has handled a message: ErrStopped if it stops first.
func (i *Instance) Wait(ctx context.Context, done <-chan struct{}) error {
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-i.stopped:
		select {
		case <-done:
			return nil
		default:
			return kernel.ErrWorldStopped
		}
	}
}

// Step runs one tick. Nothing here may block or touch the database.
func (i *Instance) Step(n uint64, _ time.Duration) {
	i.beginTick(n)
	i.takeInbox()
	i.stepMatchStart()
	changed := i.moveBodies()
	i.advanceMobs(n)
	i.landEffects()
	i.settleOutcomes()
	i.stepPlaces()
	i.stepLoot()
	i.tellTick(n, changed)
}

// beginTick starts tick n: the clock is read once, and the events the last tick left over open this one.
func (i *Instance) beginTick(n uint64) {
	i.tick = n
	i.now = i.deps.Now()
	i.events = append(i.events[:0], i.later...)
	i.later = i.later[:0]
	i.ground.Begin(n)
}

// takeInbox is what the map was asked since the last tick, and the players its match let go.
func (i *Instance) takeInbox() {
	i.drain()
	i.mode().dropAway(i)
}

// stepMatchStart is what a match and the map's hand-offs begin the tick with, and the bots' decisions.
func (i *Instance) stepMatchStart() {
	i.mode().begin(i)
	i.pendingMatches()
	i.pendingPortals()
	i.mode().think(i)
}

// moveBodies moves the players by their inputs and releases the presses waiting on them; it returns whose views changed.
func (i *Instance) moveBodies() []kernel.CharacterID {
	changed := i.simulate()
	i.releasePresses()
	return changed
}

// advanceMobs moves the map's mobs and tells of the attacks they began.
func (i *Instance) advanceMobs(n uint64) {
	if len(i.order) == 0 {
		i.arena.Rest(n)
	} else {
		i.arena.Step(n, i.living(), i.interest.awake())
	}
	i.creditDots()
	for _, e := range i.arena.Started() {
		i.atSourceAndPoint(model.EntityRef{Mob: e.Mob}, e.ToX, e.ToZ, i.deps.Push.MobAttacked(e))
	}
}

// landEffects is what lands this tick: buffs ending, statuses, wind-ups, skills, attacks and the mobs' hits.
func (i *Instance) landEffects() {
	i.expireBuffs()
	i.runStatuses()
	i.landWindUps()
	i.castSkills()
	i.resolveAttacks()
	i.mobHits()
}

// settleOutcomes is who is down or back up, and how a round or a battle stands after it.
func (i *Instance) settleOutcomes() {
	i.settleDowns()
	i.deathsAndRespawns()
	i.mode().judge(i)
	i.mode().runBattle(i)
}

// stepPlaces is what the map's places do: teleports, areas, waypoints, bosses, trades and exploring, and each second's regen.
func (i *Instance) stepPlaces() {
	i.stepComponents() // the teleports, areas and waypoints, the field bosses, the trades, what players uncover
	if i.tick%i.ticksFor(time.Second) == 0 {
		i.regen()
		i.tellSpots()
	}
}

// stepLoot settles what the ground's pouches came to.
func (i *Instance) stepLoot() {
	for _, s := range i.ground.Step() {
		i.settle(s)
	}
}

// tellTick is what the tick tells its players: HP, quests, the checkpoints due, the parties, the match and the frame.
func (i *Instance) tellTick(n uint64, changed []kernel.CharacterID) {
	i.tellHP()
	i.tellQuests()
	for _, id := range i.order {
		if p := i.players[id]; p.slot == n%i.ticksPer {
			i.checkpoint(p)
		}
	}
	i.retellParties()
	i.mode().tellMatch(i)
	i.broadcast(changed)
}

func (i *Instance) drain() {
	for range drainLimit {
		var m message
		select {
		case m = <-i.inbox:
		default:
			return
		}
		m.apply(i)
	}
}

// settled posts a grant call's answer to the tick, unless the map has stopped and nothing drains the inbox.
func (i *Instance) settled(ctx context.Context, r loot.Result) {
	select {
	case i.inbox <- settleMsg{result: r}:
	case <-i.stopped:
	case <-ctx.Done():
	}
}

// settle tells a pouch's owner what came of its items, and the party members on the map what they took.
func (i *Instance) settle(s loot.Settled) {
	for _, e := range s.Inventory {
		i.tell(s.Owner, i.deps.Push.InventoryChanged(e))
	}
	for _, e := range s.Wallet {
		i.tell(s.Owner, i.deps.Push.WalletChanged(e))
	}
	for _, l := range s.Loot {
		msg := i.deps.Push.Loot(l)
		i.tell(s.Owner, msg)
		if l.Kind != model.LootTaken {
			continue
		}
		for _, id := range i.deps.Parties.Party(s.Owner.ID).Members {
			if p, ok := i.players[id]; ok && id != s.Owner.ID {
				i.only(p, msg)
			}
		}
	}
}

// tell sends a pouch's owner an event of their own, with the tick's broadcast, or now through their sink if they left the map.
func (i *Instance) tell(o loot.Owner, msg any) {
	if p, ok := i.players[o.ID]; ok {
		i.only(p, msg)
		return
	}
	o.Sink.Send(i.tick, msg) // they left through a portal or a death since, or logged out
}

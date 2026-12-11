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
	model "finga/internal/model/world"
	"finga/internal/shared/explore"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/sim"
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
	foes     foes // each tick's fighters' bodies, for the ticks an input's view may name
	players  map[kernel.CharacterID]*player
	order    []kernel.CharacterID // join order, so iteration is deterministic
	ticksPer uint64               // ticks between a player's checkpoints
	nextSlot uint64               // the sweep tick, mod ticksPer, the next player to join gets
	numbers  uint32               // the last number a player was given on this map, for the steps that name them
	mobSent  map[uint64]sentMob   // each mob's baseline for its steps: the view last sent, and its place and yaw in whole units

	bosses []*bossSlot    // the map's field bosses, up or beaten
	trades []*tradeRun    // the trades between this map's players, in the order they began
	place  *explore.Place // a place below's exploration grid; nil on a region and a match's map
	// stones is, by interest cell, the waypoints whose finding circle reaches into it; nil on a map without any.
	stones [][]int

	events []model.Event // map-wide events of the current tick
	later  []model.Event // events raised after a tick's were sent, which open the next tick's
	casts  []skillMsg    // this tick's skill uses, resolved after movement
}

// message is what the tick drains from the inbox.
//
//sumtype:decl
type message interface{ message() }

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

func (*joinMsg) message()    {}
func (leaveMsg) message()    {}
func (inputMsg) message()    {}
func (attackMsg) message()   {}
func (settleMsg) message()   {}
func (portalMsg) message()   {}
func (equipMsg) message()    {}
func (equippedMsg) message() {}
func (chatMsg) message()     {}
func (useMsg) message()      {}
func (bossesMsg) message()   {}
func (holdMsg) message()     {}
func (rejoinMsg) message()   {}
func (usedMsg) message()     {}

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
		m: d.Map, data: d.Data, params: params, lowest: slices.Min(d.Map.Geometry.Terrain.Heights), tuning: t, deps: d.Services, log: d.Logger, mover: d.Mover, saves: d.Saves,
		subSteps: max(1, int(math.Round(t.TickInterval.Seconds()/params.Dt))),
		inputs:   inputTicksAt(t.TickInterval),
		inbox:    make(chan message, inboxSize),
		stopped:  make(chan struct{}),
		arena:    mobs.NewArena(mobs.Deps{Map: d.Map, Data: d.Data, Roll: roll}, mobs.Tuning{TickInterval: t.TickInterval}),
		players:  map[kernel.CharacterID]*player{},
		mobSent:  map[uint64]sentMob{},
		ticksPer: max(uint64(t.CheckpointInterval/t.TickInterval), 1),
		roll:     roll,
		interest: newInterest(d.Data.Interest(), d.Map.Geometry.SizeX, d.Map.Geometry.SizeZ),
		channel:  d.Channel,
	}
	if d.Match != nil {
		i.match = newMatch(*d.Match, d.Data.Pvp(), d.Map.Points, t.TickInterval)
		i.addBots()
	}
	i.bosses = bossSlots(d.Map)
	i.stones = stonesNear(d.Map.Waypoints, i.interest)
	if d.Match == nil {
		i.place = d.Map.Explore
	}
	for _, s := range i.bosses {
		i.raise(s) // up from the start, before anyone is here to hear it
	}
	i.ground = loot.NewGround(loot.Deps{
		MapID: d.Map.ID, Items: d.Items, ItemCalls: d.ItemCalls, Observer: d.Batches, Traces: d.Traces, Roll: roll, Data: d.Data, Rest: i.rest, Collects: i.collects, Logger: d.Logger, Settle: i.settled,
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
	i.tick = n
	i.events = append(i.events[:0], i.later...)
	i.later = i.later[:0]
	i.ground.Begin(n)
	i.drain()
	i.dropAway()
	i.stepMatch()
	i.pendingMatches()
	i.pendingPortals()
	i.thinkBots()
	changed := i.simulate()
	i.releasePresses()
	if len(i.order) == 0 {
		i.arena.Rest(n)
	} else {
		i.arena.Step(n, i.living(), i.interest.awake())
	}
	i.creditDots()
	for _, e := range i.arena.Started() {
		i.events = append(i.events, e)
	}
	i.expireBuffs()
	i.runStatuses()
	i.landWindUps()
	i.castSkills()
	i.resolveAttacks()
	i.mobHits()
	i.settleDowns()
	i.deathsAndRespawns()
	i.judgeRound()
	i.stepBattle()
	i.teleports()
	i.trackAreas()
	i.trackWaypoints(time.Now())
	i.stepBosses()
	i.stepTrades()
	i.stepExploring()
	if n%i.ticksFor(time.Second) == 0 {
		i.regen()
		i.tellSpots()
	}
	for _, s := range i.ground.Step() {
		i.settle(s)
	}
	i.tellHP()
	i.tellQuests()
	for _, id := range i.order {
		if p := i.players[id]; p.slot == n%i.ticksPer {
			i.checkpoint(p)
		}
	}
	i.retellParties()
	i.tellMatch()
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
		switch m := m.(type) {
		case *joinMsg:
			i.add(m)
		case inputMsg:
			if p, ok := i.players[m.id]; ok && !i.away(m.id) {
				p.pending = enqueueInput(p.pending, m, p.lastSeq)
			}
		case attackMsg:
			if p, ok := i.players[m.id]; ok && !i.away(m.id) {
				p.pressedAttack(m.aim, m.target)
			}
		case settleMsg:
			i.settle(i.ground.Settle(m.result))
		case portalMsg:
			i.atSeq(m.id, m.seq, func() { i.pressPortal(m.id, m.done) }, func(err error) { m.done <- err })
		case equipMsg:
			if !i.refused(m.done) {
				i.startEquip(m)
			}
		case equippedMsg:
			i.settleEquip(m)
		case pointsMsg:
			if !i.refused(m.done) {
				i.settlePoints(m)
			}
		case paidMsg:
			i.settleReset(m)
		case skillPointsMsg:
			if !i.refused(m.done) {
				i.settleSkillPoints(m)
			}
		case traitMsg:
			if !i.refused(m.done) {
				i.chooseTrait(m)
			}
		case skillMsg:
			if i.away(m.id) {
				m.done <- ErrSinkClosed
				break
			}
			if p, ok := i.players[m.id]; ok {
				p.pressedSkill()
			}
			if p := i.players[m.id]; p != nil && (p.state.Plunging || p.state.Flying) { // a dive may start or end in the inputs waiting: judged on the body as the press's input leaves it, as the client does
				i.atSeq(m.id, m.seq, func() { i.queueCast(m) }, func(err error) { m.done <- err })
				break
			}
			i.queueCast(m)
		case teleportMsg:
			if !i.refused(m.done) {
				i.startTeleport(m)
			}
		case switchMsg:
			i.startSwitch(m)
		case shopMsg:
			i.startShop(m)
		case shopDoneMsg:
			i.settleShop(m)
		case tradeMsg:
			i.startTrade(m)
		case offeredMsg:
			i.settleOffered(m)
		case swappedMsg:
			i.settleSwapped(m)
		case soldMsg:
			i.settleSold(m)
		case talkMsg:
			i.atSeq(m.id, m.seq, func() { i.talk(m) }, func(err error) { m.done <- err })
		case questMsg:
			i.atSeq(m.id, m.seq, func() { i.quest(m) }, func(err error) { m.done <- err })
		case handedInMsg:
			i.settleHandIn(m)
		case promoteMsg:
			i.atSeq(m.id, m.seq, func() { i.promote(m) }, func(err error) { m.done <- err })
		case takeMsg:
			i.atSeq(m.id, m.seq, func() { i.startTake(m) }, func(err error) { m.done <- takeAnswer{err: err} })
		case lookMsg:
			if !i.refused(m.done) {
				i.startLook(m)
			}
		case lookedMsg:
			i.settleLook(m)
		case giftedMsg:
			i.settlePromotion(m)
		case featsMsg:
			i.settleFeats(m)
		case metFeatsMsg:
			i.askMetFeats(m)
		case useMsg:
			if !i.refused(m.done) {
				i.startUse(m)
			}
		case forfeitMsg:
			i.forfeit(m)
		case toMatchMsg:
			i.goToMatch(m)
		case fightMsg:
			i.canFight(m)
		case buildMsg:
			i.setBuild(m)
		case usedMsg:
			i.settleUse(m)
		case bossesMsg:
			m.done <- i.areaBosses()
		case holdMsg:
			m.done <- i.hold(m.id, m.conn)
		case rejoinMsg:
			v, err := i.rejoin(m.id, m.conn, m.sink)
			m.done <- rejoined{view: v, err: err}
		case chatMsg:
			if _, ok := i.players[m.from]; ok {
				i.events = append(i.events, model.Chat{Tick: i.tick, Sender: m.from, SenderName: m.name, Text: m.text})
			}
		case leaveMsg:
			if p, ok := i.players[m.id]; ok && (m.conn == "" || p.Connection == m.conn) {
				i.remove(m.id)
			}
			if m.done != nil {
				close(m.done)
			}
		}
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
		i.tell(s.Owner, e)
	}
	for _, e := range s.Wallet {
		i.tell(s.Owner, e)
	}
	for _, l := range s.Loot {
		i.tell(s.Owner, l)
		if l.Kind != model.LootTaken {
			continue
		}
		for _, id := range i.deps.Parties.Party(s.Owner.ID).Members {
			if p, ok := i.players[id]; ok && id != s.Owner.ID {
				p.private = append(p.private, l)
			}
		}
	}
}

// tell sends a pouch's owner an event of their own, with the tick's broadcast, or now through their sink if they left the map.
func (i *Instance) tell(o loot.Owner, e model.Event) {
	if p, ok := i.players[o.ID]; ok {
		p.private = append(p.private, e)
		return
	}
	o.Sink.Send(e) // they left through a portal or a death since, or logged out
}

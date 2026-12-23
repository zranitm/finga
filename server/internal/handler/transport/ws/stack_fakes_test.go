package ws_test

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/infra/push/message"

	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"finga/internal/application/account"
	"finga/internal/application/item"
	"finga/internal/application/pvp"
	"finga/internal/application/social"
	"finga/internal/application/world"
	"finga/internal/handler/transport/ws"
	"finga/internal/infra/push"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/sim"
	"finga/pkg/observability/operation"
	"finga/pkg/observability/tracing"
	"finga/pkg/transient"
	"finga/pkg/uuidv7"
)

// traces samples as the server does, and spans records every span it samples.
var traces, spans = serverTraces()

func serverTraces() (*tracing.Provider, *tracetest.SpanRecorder) {
	tp, err := tracing.New(
		context.Background(),
		tracing.Config{},
		tracing.Options{Service: "server", Root: ws.EntryPoint},
	)
	if err != nil {
		panic(err)
	}
	rec := tracetest.NewSpanRecorder()
	tp.RegisterSpanProcessor(rec)
	return tp, rec
}

// refusal is a module's failure under rule, the kernel's error over the module's own.
func refusal(rule error) error { return fmt.Errorf("%w: refused", rule) }

// errDown is a module's failure while what it depends on is out of reach.
var errDown = fmt.Errorf("%w: connection refused", transient.ErrUnavailable)

func traceID(ctx context.Context) string { return trace.SpanContextFromContext(ctx).TraceID().String() }

// copied is a copy of what a fake recorded, read under its lock.
func copied[T any](mu *sync.Mutex, s *[]T) []T {
	mu.Lock()
	defer mu.Unlock()
	return slices.Clone(*s)
}

// pusher is the maps' push as the fake world makes it: through the server's router, a frame to each of its recipients' connections as the maps cut it.
type pusher struct {
	mu     sync.Mutex
	router *push.Router
}

func (p *pusher) use(r *push.Router) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.router = r
}

// send pushes d and reports whether the server held every connection it was for.
func (p *pusher) send(d world.Delivery) bool {
	p.mu.Lock()
	port := p.router.World(message.NewCache())
	p.mu.Unlock()
	fr, ok := d.Event.(world.Frame)
	if !ok {
		return port.Push(kernel.ToConnection(d.Conn), d)
	}
	held := true
	for _, r := range fr.Recipients {
		held = port.Push(
			kernel.ToConnection(r.Connection),
			world.Delivery{Tick: d.Tick, Event: world.Framed{Frame: &fr, To: r}},
		) &&
			held
	}
	return held
}

// fakeAccount is the account module: the tokens it knows, the sessions it ended, and its stream of session ends.
type fakeAccount struct {
	out       account.Push // the session ends reach the server through the router
	mu        sync.Mutex
	tokens    map[string]account.Principal
	rotations int
	expired   map[kernel.SessionID]bool
	rotateErr error // every Rotate fails with it
}

func newFakeAccount() *fakeAccount {
	return &fakeAccount{
		expired: map[kernel.SessionID]bool{},
		tokens: map[string]account.Principal{
			tokenAlice: {AccountID: alice, SessionID: sessAlice},
			tokenBob:   {AccountID: bob, SessionID: sessBob},
		},
	}
}

func (f *fakeAccount) Validate(_ context.Context, token string) (account.Principal, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.tokens[token]
	if !ok {
		return account.Principal{}, refusal(kernel.ErrUnauthenticated)
	}
	return p, nil
}

// Rotate hands out a fresh token per call; Check consults the expired set.
func (f *fakeAccount) Rotate(_ context.Context, sessionID kernel.SessionID) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rotations++
	if f.rotateErr != nil {
		return "", f.rotateErr
	}
	return "rotated-" + sessionID.String()[:8] + "-" + fmt.Sprint(f.rotations), nil
}

func (f *fakeAccount) Check(_ context.Context, sessionID kernel.SessionID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.expired[sessionID] {
		return refusal(kernel.ErrUnauthenticated)
	}
	return nil
}

func (f *fakeAccount) expire(sessionID kernel.SessionID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expired[sessionID] = true
}

// useRouter makes the router the way this module ends sessions.
func (f *fakeAccount) useRouter(r *push.Router) { f.out = r.Account() }

// fakeWorld is the world module; Join sends what came before and a Snapshot on the stream before answering.
type fakeWorld struct {
	deliveries *pusher
	forfeits   []world.Presence
	forfeitErr error
	mu         sync.Mutex
	chars      map[kernel.CharacterID]fakeCharacter
	conns      map[kernel.CharacterID]string // the connection each character last joined through
	joinErr    error
	leaveFails int              // the next Leave calls fail as a map too busy to take them
	leaveGate  chan struct{}    // when set, Leave answers only once it closes
	before     []world.Delivery // sent ahead of each Snapshot, as an older connection's
	joined     []joinCall
	left       []world.Presence
	drops      []world.Presence // the leaves that were drops
	leaveIDs   []string         // each Leave's trace ID
	inputs     []inputCall
	attacks    []attackCall
	portals    []world.Presence
	says       []sayCall
	equips     []equipCall
	enhances   []enhanceCall
	trades     []world.TradeAct
	holding    []kernel.ItemID
	looks      []lookCall
	takes      [][]world.Pick
	taken      []world.PickAnswer // TakeLoot answers with them
	unequips   []unequipCall
	equipErr   error // Equip and Unequip fail with it
	uses       []useCall
	useErr     error // UseItem fails with it
	spends     []spendCall
	resets     []resetCall
	invests    []investCall
	traits     []traitCall
	casts      []castCall
	castErr    error // UseSkill fails with it
	teleports  []teleportCall
	tpErr      error // Teleport fails with it
	switches   []switchCall
	channels   world.Channels   // the list Channels answers
	bosses     []world.AreaBoss // the list Bosses answers
	promotes   []promoteCall
	promoteErr error                  // Promote fails with it
	pointsErr  error                  // SpendPoints, ResetPoints, SpendSkillPoints and ChooseTrait fail with it
	quests     map[string]world.Quest // the log Join reports
	timers     []skillTimer           // the skill timers Join reports
	questCalls []questCall            // Talk, AcceptQuest, AbandonQuest and HandInQuest
	questErr   error                  // the four fail with it
	nearErr    error                  // every check at an NPC fails with it
	nears      []nearCall
	calls      []string      // commands in arrival order
	traceIDs   []string      // each Join's and SwitchChannel's, in arrival order
	joinGate   chan struct{} // set: a join reports on joining, then waits for the gate to close
	joining    chan struct{}
	block      chan struct{} // when set, Attack and TakeLoot wait for it (or their context)
	blocked    chan error    // they report here that they're waiting, then why they stopped
	tick       uint64
	tickRate   int          // what Join reports; 30 when unset
	leaveErr   error        // every Leave fails with it, as a module refusing for good
	ops        atomic.Int64 // every call the server made
}

type fakeCharacter struct {
	account kernel.AccountID
	view    *world.View
	x, z    float64 // where it joins
}

// The world's calls as the fake recorded them.
type (
	joinCall struct {
		account kernel.AccountID
		p       world.Presence
	}
	inputCall struct {
		p    world.Presence
		seq  uint32
		keys sim.Input
		view uint32
	}
	attackCall struct {
		p      world.Presence
		aim    float32
		target world.EntityRef
	}
	sayCall struct {
		p          world.Presence
		name, text string
	}
	equipCall struct {
		p         world.Presence
		key       string
		item      kernel.ItemID
		equipSlot string
	}
	enhanceCall struct {
		p    world.Presence
		npc  string
		key  string
		item kernel.ItemID
		at   int
	}
	lookCall struct {
		p    world.Presence
		key  string
		look world.Look
	}
	unequipCall struct {
		p              world.Presence
		key, equipSlot string
		toSlot         *int
	}
	useCall struct {
		p        world.Presence
		key      string
		item     kernel.ItemID
		template string
	}
	spendCall struct {
		p        world.Presence
		expected int
		points   gamedata.Stats
	}
	resetCall struct {
		p        world.Presence
		expected int
	}
	traitCall struct {
		p            world.Presence
		skill, trait string
	}
	investCall struct {
		p        world.Presence
		expected int
		points   map[string]int
	}
	castCall struct {
		p   world.Presence
		use world.SkillUse
		seq uint32
	}
	teleportCall struct {
		p        world.Presence
		waypoint string
		seq      uint32
	}
	switchCall struct {
		p       world.Presence
		channel int
		seq     uint32
	}
	promoteCall struct {
		p     world.Presence
		npc   string
		class kernel.Class
	}
	questCall struct {
		method     string
		p          world.Presence
		npc, quest string
	}
)

// skillTimer is a cooldown or a buff as the character's checkpoint holds it, left from the join on.
type skillTimer struct {
	skill  string
	buff   bool // else a cooldown
	left   time.Duration
	points int
	trait  string
}

func newFakeWorld() *fakeWorld {
	return &fakeWorld{
		deliveries: &pusher{},
		chars: map[kernel.CharacterID]fakeCharacter{
			aylaID: {
				alice,
				&world.View{
					ID:    aylaID,
					Name:  "Ayla",
					Class: "warrior",
					Level: 1,
					HP:    204,
					MaxHP: 204,
					MapID: "town",
					Stats: gamedata.Stats{STR: 12},
				},
				13,
				2,
			},
			robinID: {
				alice,
				&world.View{ID: robinID, Name: "Robin", Class: "bowman", Level: 1, HP: 105, MaxHP: 105, MapID: "town"},
				12.5,
				2,
			},
			brunoID: {
				bob,
				&world.View{ID: brunoID, Name: "Bruno", Class: "warrior", Level: 1, HP: 204, MaxHP: 204, MapID: "town"},
				15.625,
				2,
			},
		},
		conns: map[kernel.CharacterID]string{},
	}
}

// useRouter has the fake push through the server's router.
func (f *fakeWorld) useRouter(r *push.Router) { f.deliveries.use(r) }

func (f *fakeWorld) Join(
	ctx context.Context,
	acc kernel.AccountID,
	p world.Presence,
) (world.View, error) {
	f.ops.Add(1)
	f.mu.Lock()
	f.traceIDs = append(f.traceIDs, traceID(ctx))
	gate, joining := f.joinGate, f.joining
	f.mu.Unlock()
	if gate != nil {
		joining <- struct{}{}
		select {
		case <-gate:
		case <-ctx.Done():
			go func() {
				<-gate
				_, _ = f.land(acc, p) // the map still applies the join it took; only the reply is lost
			}()
			return world.View{}, ctx.Err()
		}
	}
	return f.land(acc, p)
}

// land joins the character as its map applies the join.
func (f *fakeWorld) land(acc kernel.AccountID, p world.Presence) (world.View, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.joinErr != nil {
		return world.View{}, f.joinErr
	}
	c, ok := f.chars[p.Character]
	if !ok || c.account != acc {
		return world.View{}, refusal(kernel.ErrCharacterNotFound)
	}
	f.joined = append(f.joined, joinCall{account: acc, p: p})
	f.conns[p.Character] = p.Conn
	for _, d := range f.before {
		d.Character, d.Conn = p.Character, "conn-older"
		if fr, ok := d.Event.(world.Frame); ok {
			to := make([]world.Recipient, 0, len(fr.Recipients))
			for _, r := range fr.Recipients {
				r.Character, r.Connection = p.Character, "conn-older"
				to = append(to, r)
			}
			fr.Recipients = to
			d.Event = fr
		}
		f.deliveries.send(d)
	}
	f.tick++
	v := *c.view
	snapshot := world.Snapshot{
		MapID: v.MapID,
		Players: []world.PlayerView{
			{
				ID:    v.ID,
				Name:  v.Name,
				Class: v.Class,
				Level: v.Level,
				HP:    v.HP,
				MaxHP: v.MaxHP,
				State: sim.State{X: c.x, Z: c.z, HZ: 1},
			},
		},
	}
	f.deliveries.send(
		world.Delivery{
			Character: p.Character,
			Conn:      p.Conn,
			Tick:      f.tick,
			Starts:    true,
			Event:     snapshot,
		},
	)
	v.TickRateHz = cmp.Or(f.tickRate, 30)
	v.JoinSeq = uint64(len(f.joined))
	v.Quests = maps.Clone(f.quests)
	v.Timers = world.SkillTimers{Cooldowns: map[string]time.Time{}, Buffs: map[string]world.BuffTimer{}}
	for _, s := range f.timers {
		if s.buff {
			v.Timers.Buffs[s.skill] = world.BuffTimer{Until: time.Now().Add(s.left), Points: s.points, Trait: s.trait}
		} else {
			v.Timers.Cooldowns[s.skill] = time.Now().Add(s.left)
		}
	}
	return v, nil
}

// save is the character's checkpoint, which the next join loads.
func (f *fakeWorld) save(id kernel.CharacterID, mapID string, x, z float64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.chars[id]
	v := *c.view
	v.MapID = mapID
	c.view, c.x, c.z = &v, x, z
	f.chars[id] = c
}

func (f *fakeWorld) joins() []joinCall             { return copied(&f.mu, &f.joined) }
func (f *fakeWorld) leaves() []world.Presence      { return copied(&f.mu, &f.left) }
func (f *fakeWorld) dropList() []world.Presence    { return copied(&f.mu, &f.drops) }
func (f *fakeWorld) leaveTraceIDs() []string       { return copied(&f.mu, &f.leaveIDs) }
func (f *fakeWorld) inputList() []inputCall        { return copied(&f.mu, &f.inputs) }
func (f *fakeWorld) attackList() []attackCall      { return copied(&f.mu, &f.attacks) }
func (f *fakeWorld) portalList() []world.Presence  { return copied(&f.mu, &f.portals) }
func (f *fakeWorld) sayList() []sayCall            { return copied(&f.mu, &f.says) }
func (f *fakeWorld) traceIDList() []string         { return copied(&f.mu, &f.traceIDs) }
func (f *fakeWorld) callList() []string            { return copied(&f.mu, &f.calls) }
func (f *fakeWorld) useCalls() []useCall           { return copied(&f.mu, &f.uses) }
func (f *fakeWorld) castCalls() []castCall         { return copied(&f.mu, &f.casts) }
func (f *fakeWorld) teleportCalls() []teleportCall { return copied(&f.mu, &f.teleports) }
func (f *fakeWorld) switchCalls() []switchCall     { return copied(&f.mu, &f.switches) }
func (f *fakeWorld) promoteCalls() []promoteCall   { return copied(&f.mu, &f.promotes) }
func (f *fakeWorld) skillPointsCalls() []investCall {
	return copied(&f.mu, &f.invests)
}
func (f *fakeWorld) traitCalls() []traitCall { return copied(&f.mu, &f.traits) }
func (f *fakeWorld) questList() []questCall  { return copied(&f.mu, &f.questCalls) }

func (f *fakeWorld) inputCount() int { return len(f.inputList()) }

func (f *fakeWorld) pointsCalls() ([]spendCall, []resetCall) {
	return copied(&f.mu, &f.spends), copied(&f.mu, &f.resets)
}

func (f *fakeWorld) enhanceCalls() []enhanceCall { return copied(&f.mu, &f.enhances) }

func (f *fakeWorld) equipCalls() ([]equipCall, []unequipCall) {
	return copied(&f.mu, &f.equips), copied(&f.mu, &f.unequips)
}

// Drop is a leave off a match, as the world takes it; drops records it.
func (f *fakeWorld) Drop(ctx context.Context, p world.Presence) error {
	f.mu.Lock()
	f.drops = append(f.drops, p)
	f.mu.Unlock()
	return f.Leave(ctx, p)
}

func (f *fakeWorld) Leave(ctx context.Context, p world.Presence) error {
	f.ops.Add(1)
	f.mu.Lock()
	f.left = append(f.left, p)
	f.leaveIDs = append(f.leaveIDs, traceID(ctx))
	if f.leaveFails > 0 {
		f.leaveFails--
		f.mu.Unlock()
		return refusal(kernel.ErrMapBusy)
	}
	if f.leaveErr != nil {
		err := f.leaveErr
		f.mu.Unlock()
		return err
	}
	gate := f.leaveGate
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (f *fakeWorld) Input(_ context.Context, p world.Presence, seq uint32, in sim.Input, view uint32) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inputs = append(f.inputs, inputCall{p: p, seq: seq, keys: in, view: view})
	f.calls = append(f.calls, fmt.Sprintf("input %d", seq))
	return nil
}

func (f *fakeWorld) Attack(ctx context.Context, p world.Presence, aim float32, target world.EntityRef) error {
	f.ops.Add(1)
	f.mu.Lock()
	f.attacks = append(f.attacks, attackCall{p: p, aim: aim, target: target})
	f.calls = append(f.calls, "attack")
	block, blocked := f.block, f.blocked
	f.mu.Unlock()
	if block != nil {
		blocked <- nil
		select {
		case <-block:
			blocked <- nil
		case <-ctx.Done():
			blocked <- ctx.Err()
			return ctx.Err()
		}
	}
	return nil
}

func (f *fakeWorld) EnterPortal(_ context.Context, p world.Presence) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.portals = append(f.portals, p)
	f.calls = append(f.calls, "portal")
	return nil
}

func (f *fakeWorld) Say(_ context.Context, p world.Presence, name, text string) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.says = append(f.says, sayCall{p: p, name: name, text: text})
	return nil
}

func (f *fakeWorld) SetLook(_ context.Context, p world.Presence, key string, look world.Look) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.looks = append(f.looks, lookCall{p: p, key: key, look: look})
	return f.equipErr
}

func (f *fakeWorld) lookCalls() []lookCall { return copied(&f.mu, &f.looks) }

func (f *fakeWorld) TakeLoot(ctx context.Context, _ world.Presence, picks []world.Pick) ([]world.PickAnswer, error) {
	f.ops.Add(1)
	f.mu.Lock()
	f.takes = append(f.takes, picks)
	f.calls = append(f.calls, "take")
	block, blocked := f.block, f.blocked
	f.mu.Unlock()
	if block != nil {
		blocked <- nil
		select {
		case <-block:
			blocked <- nil
		case <-ctx.Done():
			blocked <- ctx.Err()
			return nil, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.taken, f.equipErr
}

func (f *fakeWorld) takeCalls() [][]world.Pick { return copied(&f.mu, &f.takes) }

func (f *fakeWorld) Equip(_ context.Context, p world.Presence, key string, it kernel.ItemID, equipSlot string) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.equips = append(f.equips, equipCall{p: p, key: key, item: it, equipSlot: equipSlot})
	return f.equipErr
}

func (f *fakeWorld) Enhance(_ context.Context, p world.Presence, npc, key string, it kernel.ItemID, at int) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enhances = append(f.enhances, enhanceCall{p: p, npc: npc, key: key, item: it, at: at})
	return f.equipErr
}

func (f *fakeWorld) Trade(_ context.Context, _ world.Presence, act world.TradeAct) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.trades = append(f.trades, act)
	return f.equipErr
}

func (f *fakeWorld) tradeActs() []world.TradeAct { return copied(&f.mu, &f.trades) }

func (f *fakeWorld) Held(_ kernel.CharacterID, items ...kernel.ItemID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.ContainsFunc(items, func(id kernel.ItemID) bool { return slices.Contains(f.holding, id) })
}

func (f *fakeWorld) holdItems(items ...kernel.ItemID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.holding = items
}

func (f *fakeWorld) Unequip(_ context.Context, p world.Presence, key, equipSlot string, toSlot *int) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unequips = append(f.unequips, unequipCall{p: p, key: key, equipSlot: equipSlot, toSlot: toSlot})
	return f.equipErr
}

func (f *fakeWorld) UseItem(_ context.Context, p world.Presence, key string, it kernel.ItemID, template string) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uses = append(f.uses, useCall{p: p, key: key, item: it, template: template})
	return f.useErr
}

func (f *fakeWorld) SpendPoints(_ context.Context, p world.Presence, expected int, points gamedata.Stats) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.spends = append(f.spends, spendCall{p: p, expected: expected, points: points})
	return f.pointsErr
}

func (f *fakeWorld) ResetPoints(_ context.Context, p world.Presence, expected int) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resets = append(f.resets, resetCall{p: p, expected: expected})
	return f.pointsErr
}

func (f *fakeWorld) SpendSkillPoints(_ context.Context, p world.Presence, expected int, points map[string]int) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.invests = append(f.invests, investCall{p: p, expected: expected, points: points})
	return f.pointsErr
}

func (f *fakeWorld) ChooseTrait(_ context.Context, p world.Presence, skill, trait string) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.traits = append(f.traits, traitCall{p: p, skill: skill, trait: trait})
	return f.pointsErr
}

func (f *fakeWorld) UseSkill(_ context.Context, p world.Presence, use world.SkillUse, seq uint32) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.casts = append(f.casts, castCall{p: p, use: use, seq: seq})
	return f.castErr
}

func (f *fakeWorld) Teleport(_ context.Context, p world.Presence, waypoint string, seq uint32) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.teleports = append(f.teleports, teleportCall{p: p, waypoint: waypoint, seq: seq})
	return f.tpErr
}

func (f *fakeWorld) SwitchChannel(ctx context.Context, p world.Presence, n int, seq uint32) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.traceIDs = append(f.traceIDs, traceID(ctx))
	f.switches = append(f.switches, switchCall{p: p, channel: n, seq: seq})
	return f.tpErr
}

func (f *fakeWorld) Channels(context.Context, world.Presence) (world.Channels, error) {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.channels, nil
}

func (f *fakeWorld) Bosses(context.Context, world.Presence) ([]world.AreaBoss, error) {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bosses, nil
}

func (f *fakeWorld) Promote(_ context.Context, p world.Presence, npc string, class kernel.Class) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.promotes = append(f.promotes, promoteCall{p: p, npc: npc, class: class})
	return f.promoteErr
}

func (f *fakeWorld) Talk(_ context.Context, p world.Presence, npc string) error {
	f.ops.Add(1)
	return f.questCall(questCall{method: "Talk", p: p, npc: npc})
}

func (f *fakeWorld) AcceptQuest(_ context.Context, p world.Presence, npc, quest string) error {
	f.ops.Add(1)
	return f.questCall(questCall{method: "AcceptQuest", p: p, npc: npc, quest: quest})
}

func (f *fakeWorld) AbandonQuest(_ context.Context, p world.Presence, quest string) error {
	f.ops.Add(1)
	return f.questCall(questCall{method: "AbandonQuest", p: p, quest: quest})
}

func (f *fakeWorld) HandInQuest(_ context.Context, p world.Presence, npc, quest string) error {
	f.ops.Add(1)
	return f.questCall(questCall{method: "HandInQuest", p: p, npc: npc, quest: quest})
}

func (f *fakeWorld) Forfeit(_ context.Context, p world.Presence) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.forfeits = append(f.forfeits, p)
	return f.forfeitErr
}

func (f *fakeWorld) Near(_ context.Context, p world.Presence, npc string, role world.NpcRole) error {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nears = append(f.nears, nearCall{p: p, npc: npc, role: role})
	return f.nearErr
}

// nearCall is a check at an NPC as the world got it.
type nearCall struct {
	p    world.Presence
	npc  string
	role world.NpcRole
}

func (f *fakeWorld) questCall(c questCall) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.questCalls = append(f.questCalls, c)
	return f.questErr
}

// fail sets the error a group of commands fails with, nil for none.
func (f *fakeWorld) fail(to *error, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	*to = err
}

func (f *fakeWorld) failEquips(err error)    { f.fail(&f.equipErr, err) }
func (f *fakeWorld) failUses(err error)      { f.fail(&f.useErr, err) }
func (f *fakeWorld) failPoints(err error)    { f.fail(&f.pointsErr, err) }
func (f *fakeWorld) failCasts(err error)     { f.fail(&f.castErr, err) }
func (f *fakeWorld) failTeleports(err error) { f.fail(&f.tpErr, err) }
func (f *fakeWorld) failPromotes(err error)  { f.fail(&f.promoteErr, err) }
func (f *fakeWorld) failQuests(err error)    { f.fail(&f.questErr, err) }

// delta sends the character a tick's Frame of one part through its connection, with ack, the latest input applied, and the energy it holds when one is given.
func (f *fakeWorld) delta(to kernel.CharacterID, tick uint64, ack uint32, part world.Part, energy ...int) {
	f.mu.Lock()
	r := world.Recipient{Character: to, Connection: f.conns[to], Parts: []int{0}, AckSeq: ack}
	f.mu.Unlock()
	for _, e := range energy {
		r.Energy = &e
	}
	f.deliveries.send(
		world.Delivery{Tick: tick, Event: world.Frame{Parts: []world.Part{part}, Recipients: []world.Recipient{r}}},
	)
}

// frame sends one Frame to each recipient, every one through the connection it last joined by.
func (f *fakeWorld) frame(tick uint64, fr world.Frame, to ...world.Recipient) {
	f.mu.Lock()
	for k := range to {
		to[k].Connection = f.conns[to[k].Character]
	}
	f.mu.Unlock()
	fr.Recipients = to
	f.deliveries.send(world.Delivery{Tick: tick, Event: fr})
}

// frameTo is an empty Frame whose one recipient is the character through conn, with ack as its AckSeq.
func frameTo(to kernel.CharacterID, conn string, tick uint64, ack uint32) world.Delivery {
	return world.Delivery{
		Tick:  tick,
		Event: world.Frame{Recipients: []world.Recipient{{Character: to, Connection: conn, AckSeq: ack}}},
	}
}

// push sends the character an event through its connection.
func (f *fakeWorld) push(to kernel.CharacterID, tick uint64, e any) {
	f.mu.Lock()
	conn := f.conns[to]
	f.mu.Unlock()
	f.deliveries.send(world.Delivery{Character: to, Conn: conn, Tick: tick, Event: e})
}

// enter sends the character the message that takes it to mapID, through its connection.
func (f *fakeWorld) enter(to kernel.CharacterID, tick uint64, mapID string, e any) {
	f.mu.Lock()
	conn := f.conns[to]
	f.mu.Unlock()
	f.deliveries.send(world.Delivery{Character: to, Conn: conn, Tick: tick, MapID: mapID, Event: e})
}

type fakeObserver struct {
	mu       sync.Mutex
	in       map[string]int
	out      map[string]int
	online   int
	changes  int // OnlineChanged calls
	slow     int
	waiting  int      // logins waiting to register with social
	welcomes []string // each Welcome's kind
	commands []string // each command ended, as "type code"
}

func newFakeObserver() *fakeObserver {
	return &fakeObserver{in: map[string]int{}, out: map[string]int{}}
}

func (o *fakeObserver) MessageIn(t string)  { o.mu.Lock(); o.in[t]++; o.mu.Unlock() }
func (o *fakeObserver) MessageOut(t string) { o.mu.Lock(); o.out[t]++; o.mu.Unlock() }
func (o *fakeObserver) SlowConsumer()       { o.mu.Lock(); o.slow++; o.mu.Unlock() }

func (o *fakeObserver) Command(command, code string, _ time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.commands = append(o.commands, command+" "+code)
}

// commandsEnded is each command heard so far, as "type code".
func (o *fakeObserver) commandsEnded() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.commands)
}
func (o *fakeObserver) WelcomeSent(kind string, bytes int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if bytes > 0 {
		o.welcomes = append(o.welcomes, kind)
	}
}

// welcomed is each Welcome's kind so far.
func (o *fakeObserver) welcomed() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return slices.Clone(o.welcomes)
}
func (o *fakeObserver) OnlineChanged(d int) {
	o.mu.Lock()
	o.online += d
	o.changes++
	o.mu.Unlock()
}

func (o *fakeObserver) RegistrationsWaiting(d int) { o.mu.Lock(); o.waiting += d; o.mu.Unlock() }

func (o *fakeObserver) registering() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.waiting
}

// onlineAfter lets every goroutine run until it blocks, expects n online count changes, and returns the count.
func (o *fakeObserver) onlineAfter(t *testing.T, n int) int {
	t.Helper()
	synctest.Wait()
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.changes != n {
		t.Fatalf("%d changes of the online count, want %d", o.changes, n)
	}
	return o.online
}

// fakeItems is the item module, recording inventory commands.
type fakeItems struct {
	mu          sync.Mutex
	inventory   []item.Item
	moves       []itemCall[item.MoveRequest]
	discards    []itemCall[item.DiscardRequest]
	discardMany []itemCall[item.DiscardManyRequest]
	wardrobe    []itemCall[item.WardrobeRequest]
	shops       []string // each shop or market command, by name, in arrival order
	shopBuys    []itemCall[item.ShopBuyRequest]
	shopSells   []itemCall[item.ShopSellRequest]
	buyBacks    []itemCall[item.BuyBackRequest]
	lists       []itemCall[item.ListRequest]
	unlists     []itemCall[item.UnlistRequest]
	marketBuys  []itemCall[item.MarketBuyRequest]
	collects    []itemCall[item.CollectRequest]
	searches    []item.SearchRequest
	sales       []item.Sale
	listings    []item.Listing
	waiting     []item.Item
	wallet      *item.Wallet // the gold every shop or market command moved
	changed     []item.Slot
	piece       string // the piece a wardrobe add makes
	revision    uint64 // every answer's
	err         error
	gate        chan struct{} // when set, Inventory waits for it to close
	hang        bool          // a command never answers: it waits out its context
	ops         atomic.Int64  // every call the server made
	out         item.Push     // the module's pushes reach the server through the router
}

// itemCall is an inventory command as the item module got it.
type itemCall[R any] struct {
	actor item.Actor
	req   R
}

// useRouter makes the router the way this module pushes.
func (f *fakeItems) useRouter(r *push.Router) { f.out = r.Item() }

// told tells the character what a command changed, as the module does after one that worked; called with mu held.
func (f *fakeItems) told(a item.Actor, res item.Result) {
	if len(res.Changed) == 0 {
		return
	}
	f.out.Push(kernel.ToCharacter(a.Character), item.InventoryChanged{Changed: res.Changed, Revision: res.Revision})
}

func (f *fakeItems) Inventory(ctx context.Context, _ kernel.CharacterID) (item.Inventory, error) {
	f.ops.Add(1)
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return item.Inventory{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return item.Inventory{Items: slices.Clone(f.inventory), Revision: f.revision}, nil
}

func (f *fakeItems) Move(ctx context.Context, a item.Actor, r item.MoveRequest) (item.Result, error) {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.moves = append(f.moves, itemCall[item.MoveRequest]{a, r})
	res, err := f.result(ctx)
	if err == nil {
		f.told(a, res)
	}
	return res, err
}

func (f *fakeItems) Discard(ctx context.Context, a item.Actor, r item.DiscardRequest) (item.Result, error) {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.discards = append(f.discards, itemCall[item.DiscardRequest]{a, r})
	res, err := f.result(ctx)
	if err == nil {
		f.told(a, res)
	}
	return res, err
}

func (f *fakeItems) AddToWardrobe(ctx context.Context, a item.Actor, r item.WardrobeRequest) (item.Result, error) {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wardrobe = append(f.wardrobe, itemCall[item.WardrobeRequest]{a, r})
	res, err := f.result(ctx)
	res.Piece = f.piece
	if err == nil {
		f.told(a, res)
		f.out.Push(
			kernel.ToCharacter(a.Character),
			item.PiecesAdded{Piece: res.Piece},
		) // as the module tells the character of the piece it added
	}
	return res, err
}

// shopped is a shop or market command's answer, the caller holding mu: what it changed, then the gold, told to the character as the module does, the market's cause for a market command.
func (f *fakeItems) shopped(ctx context.Context, name string, a item.Actor, cause string) (item.Result, error) {
	f.ops.Add(1)
	f.shops = append(f.shops, name)
	res, err := f.result(ctx)
	if err != nil {
		return res, err
	}
	res.Wallet = f.wallet
	f.told(a, res)
	if w := f.wallet; w != nil {
		f.out.Push(
			kernel.ToCharacter(a.Character),
			item.WalletChanged{Balance: w.Balance, Delta: w.Delta, Cause: cause, Revision: w.Revision},
		)
	}
	return res, nil
}

func (f *fakeItems) ShopBuy(ctx context.Context, a item.Actor, r item.ShopBuyRequest) (item.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shopBuys = append(f.shopBuys, itemCall[item.ShopBuyRequest]{a, r})
	return f.shopped(ctx, "ShopBuy", a, "shop")
}

func (f *fakeItems) ShopSell(ctx context.Context, a item.Actor, r item.ShopSellRequest) (item.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shopSells = append(f.shopSells, itemCall[item.ShopSellRequest]{a, r})
	return f.shopped(ctx, "ShopSell", a, "shop")
}

func (f *fakeItems) BuyBack(ctx context.Context, a item.Actor, r item.BuyBackRequest) (item.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.buyBacks = append(f.buyBacks, itemCall[item.BuyBackRequest]{a, r})
	return f.shopped(ctx, "BuyBack", a, "shop")
}

func (f *fakeItems) MarketList(ctx context.Context, a item.Actor, r item.ListRequest) (item.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists = append(f.lists, itemCall[item.ListRequest]{a, r})
	return f.shopped(ctx, "MarketList", a, "market")
}

func (f *fakeItems) MarketUnlist(ctx context.Context, a item.Actor, r item.UnlistRequest) (item.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unlists = append(f.unlists, itemCall[item.UnlistRequest]{a, r})
	return f.shopped(ctx, "MarketUnlist", a, "market")
}

func (f *fakeItems) MarketBuy(ctx context.Context, a item.Actor, r item.MarketBuyRequest) (item.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.marketBuys = append(f.marketBuys, itemCall[item.MarketBuyRequest]{a, r})
	return f.shopped(ctx, "MarketBuy", a, "market")
}

func (f *fakeItems) MarketCollect(ctx context.Context, a item.Actor, r item.CollectRequest) (item.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.collects = append(f.collects, itemCall[item.CollectRequest]{a, r})
	return f.shopped(ctx, "MarketCollect", a, "market")
}

func (f *fakeItems) Sales(_ context.Context, _ kernel.CharacterID) ([]item.Sale, error) {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sales, f.err
}

func (f *fakeItems) MarketSearch(_ context.Context, s item.SearchRequest) ([]item.Listing, error) {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.searches = append(f.searches, s)
	return f.listings, f.err
}

func (f *fakeItems) MarketMine(_ context.Context, _ kernel.CharacterID) ([]item.Listing, error) {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listings, f.err
}

func (f *fakeItems) MarketWaiting(_ context.Context, _ kernel.CharacterID) ([]item.Item, error) {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.waiting, f.err
}

func (f *fakeItems) ClearBuyBack(context.Context, kernel.CharacterID) error {
	f.ops.Add(1)
	return nil
}

func (*fakeItems) Wardrobe(context.Context, kernel.AccountID) ([]item.Piece, error) { return nil, nil }

func (f *fakeItems) DiscardMany(ctx context.Context, a item.Actor, r item.DiscardManyRequest) (item.Result, error) {
	f.ops.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.discardMany = append(f.discardMany, itemCall[item.DiscardManyRequest]{a, r})
	res, err := f.result(ctx)
	if err == nil {
		f.told(a, res)
	}
	return res, err
}

// result is every command's answer; called with mu held.
// result is a command's answer, the caller holding mu; a hung module lets go of it to wait.
func (f *fakeItems) result(ctx context.Context) (item.Result, error) {
	if f.hang {
		f.mu.Unlock()
		<-ctx.Done()
		f.mu.Lock()
		return item.Result{}, ctx.Err()
	}
	if f.err != nil {
		return item.Result{}, f.err
	}
	return item.Result{Changed: f.changed, Revision: f.revision}, nil
}

// invite1, invite2 and invite9 are invites the tests deliver and answer.
var invite1, invite2, invite9 = newInviteID(), newInviteID(), newInviteID()

func newInviteID() social.InviteID {
	id, err := social.ParseInviteID(uuidv7.NewString())
	if err != nil {
		panic(err)
	}
	return id
}

// fakeSocial is the social module, pushing party lines to recipients.
type fakeSocial struct {
	out        social.Push // what the module tells a party member reaches the server through the router
	mu         sync.Mutex
	online     []social.Presence
	onlineIDs  []string // each Online's trace ID
	offline    []offlineCall
	hang       map[kernel.CharacterID]bool // Online for these waits until its context ends
	downFor    int                         // the next Online calls fail as a module whose database is out of reach
	gate       chan struct{}               // when set, Online lands only once it closes
	landed     []string                    // "online <id>" and "offline <id>", in the order they took effect
	calls      []string
	of         map[kernel.CharacterID]*social.Party // the party Online sends each character; none sent for one left out
	err        error                                // for party commands
	chatErr    error
	offlineErr error
	recipients []kernel.CharacterID // a party line goes to these

	leaveOperation string // the operation LeaveParty ran under
}

type offlineCall struct {
	id   kernel.CharacterID
	conn string
}

// fakePvp records the queue's commands, answering err, and streams what a test pushes.
type fakePvp struct {
	out    pvp.Push // what the module tells a player reaches the server through the router
	mu     sync.Mutex
	calls  []string
	err    error
	missed map[kernel.CharacterID]pvp.Missed // each Welcome's
}

func newFakePvp() *fakePvp { return &fakePvp{} }

// useRouter makes the router the way this module pushes.
func (f *fakePvp) useRouter(r *push.Router) { f.out = r.Pvp() }

func (f *fakePvp) record(call string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
	return f.err
}

func (f *fakePvp) Queue(_ context.Context, who pvp.Player, mode string) error {
	return f.record("Queue " + who.ID.String() + " " + who.Name + " " + mode)
}

func (f *fakePvp) LeaveQueue(_ context.Context, who kernel.CharacterID) error {
	return f.record("LeaveQueue " + who.String())
}

func (f *fakePvp) Answer(_ context.Context, who kernel.CharacterID, offer string, accept bool) error {
	return f.record(fmt.Sprintf("Answer %s %s %v", who, offer, accept))
}

func (f *fakePvp) Offline(who kernel.CharacterID) { _ = f.record("Offline " + who.String()) }

func (f *fakePvp) Missed(_ context.Context, id kernel.CharacterID) (pvp.Missed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.missed[id], nil
}

func (f *fakePvp) Told(_ context.Context, id kernel.CharacterID, matches []kernel.MatchID) error {
	said := "Told " + id.String()
	for _, m := range matches {
		said += " " + m.String()
	}
	return f.record(said)
}

func (f *fakePvp) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func newFakeSocial() *fakeSocial {
	return &fakeSocial{of: map[kernel.CharacterID]*social.Party{}}
}

// useRouter makes the router the way this module pushes.
func (f *fakeSocial) useRouter(r *push.Router) { f.out = r.Social() }

func (f *fakeSocial) record(s string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, s)
	return f.err
}

func (f *fakeSocial) lastCall() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[len(f.calls)-1]
}

func (f *fakeSocial) Online(ctx context.Context, p social.Presence) error {
	id := p.ID
	f.mu.Lock()
	f.online = append(f.online, p)
	f.onlineIDs = append(f.onlineIDs, traceID(ctx))
	hang, gate := f.hang[id], f.gate
	down := f.downFor > 0
	if down {
		f.downFor--
	}
	f.mu.Unlock()
	if down {
		return errDown
	}
	if hang {
		<-ctx.Done()
		return ctx.Err()
	}
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.landed = append(f.landed, "online "+id.String())
	// As the module does, for the characters a test gave an entry: the member hears their party, an empty one for nil.
	if party, ok := f.of[id]; ok {
		f.out.Push(kernel.ToCharacter(id), social.PartyState{To: id, Party: party})
	}
	return nil
}

func (f *fakeSocial) set(change func(f *fakeSocial)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

func (f *fakeSocial) onlineCalls() []social.Presence { return copied(&f.mu, &f.online) }

func (f *fakeSocial) Offline(_ context.Context, id kernel.CharacterID, conn string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.offline = append(f.offline, offlineCall{id: id, conn: conn})
	f.landed = append(f.landed, "offline "+id.String())
	return f.offlineErr
}

func (f *fakeSocial) Invite(_ context.Context, from, to kernel.CharacterID) (social.InviteID, error) {
	return invite1, f.record("invite " + from.String() + " " + to.String())
}

func (f *fakeSocial) Respond(_ context.Context, who kernel.CharacterID, invite social.InviteID, accept bool) error {
	return f.record(
		"respond " + who.String() + " " + invite.String() + " " + map[bool]string{true: "yes", false: "no"}[accept],
	)
}

func (f *fakeSocial) LeaveParty(ctx context.Context, who kernel.CharacterID) error {
	f.mu.Lock()
	f.leaveOperation = operation.Of(ctx)
	f.mu.Unlock()
	return f.record("leave " + who.String())
}

func (f *fakeSocial) Kick(_ context.Context, leader, target kernel.CharacterID) error {
	return f.record("kick " + leader.String() + " " + target.String())
}

func (f *fakeSocial) Promote(_ context.Context, leader, target kernel.CharacterID) error {
	return f.record("promote " + leader.String() + " " + target.String())
}

func (f *fakeSocial) Chat(_ context.Context, l social.Line) (social.Message, error) {
	f.mu.Lock()
	err, recipients := f.chatErr, f.recipients
	f.mu.Unlock()
	if err != nil {
		return social.Message{}, err
	}
	switch l.Channel {
	case social.ChannelMap:
	case social.ChannelParty:
		for _, id := range recipients {
			f.out.Push(
				kernel.ToCharacter(id),
				social.ChatLine{To: id, Sender: l.From, SenderName: l.FromName, Text: l.Text},
			)
		}
	default:
		return social.Message{}, refusal(kernel.ErrBadChatChannel)
	}
	return social.Message{Channel: l.Channel, Sender: l.From, SenderName: l.FromName, Text: l.Text}, nil
}

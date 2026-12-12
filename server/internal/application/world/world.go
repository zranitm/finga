// Package world is the world module's facade: the maps, the players on them and each node's stream; its types and kernel errors are the module's contract.
package world

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace"

	"finga/config"
	adapter "finga/internal/adapter/world"
	"finga/internal/application/world/holds"
	"finga/internal/application/world/instance"
	"finga/internal/application/world/itemcalls"
	"finga/internal/application/world/loot"
	"finga/internal/application/world/party"
	game "finga/internal/application/world/world"
	metrics "finga/internal/metrics/world"
	model "finga/internal/model/world"
	"finga/internal/shared/facade"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/sim"
	"finga/pkg/hub"
	"finga/pkg/panics"
	"finga/pkg/runner"
)

// Module is the world module; every call to it goes through these methods.
type Module struct {
	calls    *facade.Calls
	svc      service
	deliver  *hub.Hub[Delivery]
	results  *results
	tickRate int
	holds    *holds.Holds
}

// service is the module's application, as the facade calls it.
type service interface {
	Join(
		ctx context.Context,
		account kernel.AccountID,
		id kernel.CharacterID,
		conn string,
		sink instance.Sink,
	) (model.View, error)
	Leave(ctx context.Context, id kernel.CharacterID, conn string) error
	Drop(ctx context.Context, id kernel.CharacterID, conn string) error
	Offline(ctx context.Context, id kernel.CharacterID, do func(ctx context.Context) error) (bool, error)
	SwitchChannel(ctx context.Context, id kernel.CharacterID, conn string, n int, seq uint32) error
	Channels(id kernel.CharacterID, conn string) (model.Channels, error)
	Bosses(ctx context.Context, id kernel.CharacterID, conn string) ([]model.AreaBoss, error)
	OpenMatch(ctx context.Context, spec model.MatchSpec) error
	Bots() int
	CanFight(ctx context.Context, id kernel.CharacterID) error
	SetBuild(ctx context.Context, id kernel.CharacterID, b model.Build) error
	Forfeit(ctx context.Context, id kernel.CharacterID, conn string) error
	// Wait runs a command on the map the character is on and returns its outcome; Post only posts it, and ignores a connection that does not hold the character.
	Wait(id kernel.CharacterID, conn string, run func(*instance.Instance) error) error
	Post(id kernel.CharacterID, conn string, post func(*instance.Instance) error) error
}

// Deps are what the module is built from, the other modules it calls among them.
type Deps struct {
	Calls      *facade.Calls                      // traces, counts and times its facade calls
	Logger     *slog.Logger                       // its lines, tagged with the module
	Panics     *panics.Recorder                   // its recovered panics
	Registry   prometheus.Registerer              // where it registers its own metrics
	Tasks      runner.Tasks                       // where it adds its background jobs
	Traces     trace.TracerProvider               // for its own spans beyond its calls
	TraceRoots func(roots func(name string) bool) // adds its entry points, whose root spans start a sampled trace
	Config     config.World
	Data       *gamedata.Data
	ID         string // random per process start: the party copy watches under it
	Character  adapter.CharacterModule
	Item       adapter.ItemModule
	Social     adapter.SocialModule
}

// ports are the other modules as the world's application calls them.
type ports struct {
	social    party.Social
	equipment interface {
		instance.Equipment
		instance.HandIns
		instance.Wallet
		instance.Gifts
		instance.Feats
		instance.Looks
		instance.Potions
		instance.Shopping
		instance.Trading
		game.HandedIns
		game.Wardrobe
	}
	loot       loot.Items
	saver      game.Saver
	characters game.Characters
	starter    game.Starter
}

// portsOf adapts the other modules d gives.
func (d Deps) portsOf(rec *panics.Recorder) (ports, error) {
	if d.Character == nil || d.Item == nil || d.Social == nil {
		return ports{}, errors.New("world: give Character, Item and Social")
	}
	return ports{
		social: adapter.NewSocial(
			d.Social,
			rec,
		),
		equipment: adapter.NewEquipment(d.Item),
		loot:      adapter.NewLoot(d.Item),
		saver: adapter.NewSaver(
			d.Character,
		),
		characters: adapter.NewCharacters(d.Character),
		starter:    adapter.NewStarter(d.Item),
	}, nil
}

// New builds the maps and adds their tasks; it refuses a tick rate the movement or an action can't keep to.
func New(d Deps) (*Module, error) {
	cfg, data := d.Config, d.Data
	if err := wholeSteps(cfg.TickRateHz, data.Movement().Dt); err != nil {
		return nil, err
	}
	if err := actionsLastATick(data, cfg.TickRateHz, cfg.TickInterval()); err != nil {
		return nil, err
	}
	d.TraceRoots(loot.EntryPoint)
	log, rec := d.Logger, d.Panics
	meters, err := metrics.New(d.Registry, game.DropReasons())
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}
	others, err := d.portsOf(rec)
	if err != nil {
		return nil, err
	}
	parties := party.NewCopy(party.Deps{Social: others.social, Logger: log}, party.Options{World: d.ID})
	equipment := others.equipment
	held := holds.New()
	outcomes := newResults(func(r model.MatchResult) {
		log.ErrorContext(
			context.Background(),
			"a match's outcome found no room to wait; it goes unrated",
			"match_id",
			r.Match,
		)
	})
	itemCalls := itemcalls.NewPool(
		itemcalls.Deps{Observer: meters, Panics: rec},
		itemcalls.Options{Workers: cfg.ItemCalls.Workers},
	)
	maps := game.New(game.Deps{
		Data:         data,
		NewRoll:      newRoll,
		Now:          time.Now,
		Observer:     meters,
		Items:        others.loot,
		Batches:      meters,
		Equipment:    equipment,
		HandIns:      equipment,
		Wallet:       equipment,
		Gifts:        equipment,
		Feats:        equipment,
		Looks:        equipment,
		Potions:      equipment,
		Shopping:     equipment,
		Trading:      equipment,
		Holds:        held,
		HandedIns:    equipment,
		Wardrobe:     equipment,
		ItemCalls:    itemCalls,
		Parties:      parties,
		Traces:       d.Traces,
		Saver:        others.saver,
		Characters:   others.characters,
		Starter:      others.starter,
		Panics:       rec,
		Logger:       log,
		SaveObserver: meters,
		Channels:     meters,
		Results:      outcomes,
	}, game.Tuning{
		TickInterval:       cfg.TickInterval(),
		CheckpointInterval: cfg.CheckpointInterval,
		FlushTimeout:       cfg.FlushTimeout,
		BatchMax:           cfg.ItemCalls.BatchMax,
		ChannelCap:         cfg.Channels.Cap,
		ChannelIdle:        cfg.Channels.Idle,
	})
	d.Tasks.Task("parties", parties.Run, runner.Restartable)
	d.Tasks.Task("world", maps.Run, runner.Vital)
	d.Tasks.Task("saves", maps.Save, runner.Vital)
	d.Tasks.Task("item calls", itemCalls.Run, runner.Vital)
	return &Module{
		calls:    d.Calls,
		svc:      maps,
		deliver:  hub.New[Delivery](deliverQueue),
		results:  outcomes,
		tickRate: cfg.TickRateHz,
		holds:    held,
	}, nil
}

// wholeSteps refuses a rate whose tick splits a movement step, as the client predicts in whole steps; the rate, unlike the interval, is exact.
func wholeSteps(hz int, dt float64) error {
	steps := 1 / (float64(hz) * dt)
	if steps < 1 || math.Abs(steps-math.Round(steps)) > 1e-9 {
		return fmt.Errorf(
			"tick_rate_hz: a %d Hz tick holds %.3g movement steps of %.4gs; it must hold a whole number",
			hz,
			steps,
			dt,
		)
	}
	return nil
}

// actionsLastATick refuses a tick that outlasts an action: a basic attack or an active skill takes at least a tick, so its points fall inside it.
func actionsLastATick(data *gamedata.Data, hz int, tick time.Duration) error {
	for _, c := range data.Classes() {
		if c.Attack.Length < tick {
			return fmt.Errorf(
				"tick_rate_hz: a %d Hz tick lasts %s, longer than class %s's %s attack; every action must last at least a tick",
				hz,
				tick,
				c.ID,
				c.Attack.Length,
			)
		}
	}
	for _, s := range data.Skills() {
		stages := s.Stages
		if len(s.Traits) == 2 {
			stages = append(slices.Clone(stages), s.Traits[1].Stage)
		}
		for _, st := range stages {
			if s.Kind == gamedata.Active && st.Length < tick {
				return fmt.Errorf(
					"tick_rate_hz: a %d Hz tick lasts %s, longer than skill %s's %s at %s; every action must last at least a tick",
					hz,
					tick,
					s.ID,
					st.Length,
					st.Name,
				)
			}
		}
	}
	return nil
}

// newRoll is a map's random source, seeded afresh: combat and drops are a game's chance, not a secret.
func newRoll() model.Roll {
	return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())) //nolint:gosec // game randomness
}

// Join joins the character to its map through the server's stream, which must be open; the Snapshot follows on it.
func (m *Module) Join(ctx context.Context, node string, account kernel.AccountID, p Presence) (_ View, err error) {
	ctx, call := m.calls.Start(ctx, "Join")
	defer call.End(&err)
	sub, ok := m.deliver.Get(node)
	if !ok {
		return View{}, kernel.ErrNotSubscribed
	}
	v, err := m.svc.Join(ctx, account, p.Character, p.Conn, sink{sub: sub, character: p.Character, conn: p.Conn})
	if err != nil {
		return View{}, err
	}
	view := viewOf(v)
	view.TickRateHz = m.tickRate
	return view, nil
}

// Leave removes the player if it joined through the presence's connection, once its map has.
func (m *Module) Leave(ctx context.Context, p Presence) (err error) {
	ctx, call := m.calls.Start(ctx, "Leave")
	defer call.End(&err)
	return m.svc.Leave(ctx, p.Character, p.Conn)
}

// Drop is the presence's connection lost, its tab closed or its network gone: a match fighter's place is held for the mode's reconnect, and anywhere else it's a Leave.
func (m *Module) Drop(ctx context.Context, p Presence) (err error) {
	ctx, call := m.calls.Start(ctx, "Drop")
	defer call.End(&err)
	return m.svc.Drop(ctx, p.Character, p.Conn)
}

// Offline runs do if the character is on no map and no save of it is pending, holding it so no join starts before do returns; ran is false, and do not run, while the world holds the character. A write the world would overwrite with its next save goes through it.
func (m *Module) Offline(
	ctx context.Context,
	id kernel.CharacterID,
	do func(ctx context.Context) error,
) (ran bool, err error) {
	ctx, call := m.calls.Start(ctx, "Offline")
	defer call.End(&err)
	return m.svc.Offline(ctx, id, do)
}

// Input queues the held keys of input seq, with the view the client last applied.
func (m *Module) Input(ctx context.Context, p Presence, seq uint32, in sim.Input, view uint32) error {
	return m.post(ctx, "Input", p, func(i *instance.Instance) error { return i.Input(p.Character, seq, in, view) })
}

// Attack queues a basic attack aimed along a yaw, radians from north toward east, at the lock target first (zero for none).
func (m *Module) Attack(ctx context.Context, p Presence, aim float32, target EntityRef) error {
	return m.post(ctx, "Attack", p, func(i *instance.Instance) error { return i.Attack(p.Character, aim, target) })
}

// EnterPortal takes the portal the character stands in.
func (m *Module) EnterPortal(ctx context.Context, p Presence) error {
	return m.wait(
		ctx,
		"EnterPortal",
		p,
		func(ctx context.Context, i *instance.Instance) error { return i.EnterPortal(ctx, p.Character, p.Seq) },
	)
}

// Say is a map chat line for everyone on the map.
func (m *Module) Say(ctx context.Context, p Presence, name, text string) error {
	return m.post(ctx, "Say", p, func(i *instance.Instance) error { return i.Chat(p.Character, name, text) })
}

// Equip wears an item and answers once its stats apply.
func (m *Module) Equip(ctx context.Context, p Presence, key string, item kernel.ItemID, equipSlot string) error {
	return m.wait(ctx, "Equip", p, func(ctx context.Context, i *instance.Instance) error {
		return i.Equip(ctx, p.Character, p.Conn, key, item, equipSlot)
	})
}

// Enhance tries once to raise a weapon at the blacksmith within reach and answers once the result applies: the slots, the stats, the gold and the outcome come on the world's stream.
func (m *Module) Enhance(ctx context.Context, p Presence, npc, key string, item kernel.ItemID, at int) error {
	return m.wait(ctx, "Enhance", p, func(ctx context.Context, i *instance.Instance) error {
		return i.Enhance(ctx, p.Character, p.Conn, npc, key, item, at)
	})
}

// SetLook wears a look and answers once everyone sees it.
func (m *Module) SetLook(ctx context.Context, p Presence, key string, look Look) error {
	return m.wait(ctx, "SetLook", p, func(ctx context.Context, i *instance.Instance) error {
		return i.SetLook(ctx, p.Character, p.Conn, key, look)
	})
}

// TakeLoot takes picked items from the player's own pouches within reach, and answers each pick once the item module did: taken, or refused with the rule's error.
func (m *Module) TakeLoot(ctx context.Context, p Presence, picks []Pick) ([]PickAnswer, error) {
	return waitFor(m, ctx, "TakeLoot", p, func(ctx context.Context, i *instance.Instance) ([]PickAnswer, error) {
		return i.TakeLoot(ctx, p.Character, p.Conn, picks, p.Seq)
	})
}

// UseItem drinks a potion and answers once its HP applies.
func (m *Module) UseItem(ctx context.Context, p Presence, key string, item kernel.ItemID, template string) error {
	return m.wait(ctx, "UseItem", p, func(ctx context.Context, i *instance.Instance) error {
		return i.UseItem(ctx, p.Character, p.Conn, key, item, template)
	})
}

// Unequip puts a worn item back in the Equip tab, at toSlot if set, and answers once the stats apply.
func (m *Module) Unequip(ctx context.Context, p Presence, key, equipSlot string, toSlot *int) error {
	return m.wait(ctx, "Unequip", p, func(ctx context.Context, i *instance.Instance) error {
		return i.Unequip(ctx, p.Character, p.Conn, key, equipSlot, toSlot)
	})
}

// SpendPoints adds unspent points to the stats, if expected are unspent, and answers once the new stats apply.
func (m *Module) SpendPoints(ctx context.Context, p Presence, expected int, points gamedata.Stats) error {
	return m.wait(ctx, "SpendPoints", p, func(ctx context.Context, i *instance.Instance) error {
		return i.SpendPoints(ctx, p.Character, p.Conn, expected, points)
	})
}

// ResetPoints returns every spent point to unspent with the free reset, if expected are unspent, and answers once the new stats apply.
func (m *Module) ResetPoints(ctx context.Context, p Presence, expected int) error {
	return m.wait(ctx, "ResetPoints", p, func(ctx context.Context, i *instance.Instance) error {
		return i.ResetPoints(ctx, p.Character, p.Conn, expected)
	})
}

// SpendSkillPoints invests unspent skill points, if expected are unspent, and answers once the new sheet applies.
func (m *Module) SpendSkillPoints(ctx context.Context, p Presence, expected int, points map[string]int) error {
	return m.wait(ctx, "SpendSkillPoints", p, func(ctx context.Context, i *instance.Instance) error {
		return i.SpendSkillPoints(ctx, p.Character, p.Conn, expected, points)
	})
}

// ChooseTrait sets the trait a skill is used with, out of combat, and answers once the new sheet applies.
func (m *Module) ChooseTrait(ctx context.Context, p Presence, skill, trait string) error {
	return m.wait(ctx, "ChooseTrait", p, func(ctx context.Context, i *instance.Instance) error {
		return i.ChooseTrait(ctx, p.Character, p.Conn, skill, trait)
	})
}

// UseSkill uses an active skill pressed during input seq, and answers once the tick resolves it.
func (m *Module) UseSkill(ctx context.Context, p Presence, use SkillUse, seq uint32) error {
	in := model.SkillUse{Skill: use.Skill, Root: use.Root, Aim: use.Aim, Target: use.Target, Way: use.Way}
	return m.wait(ctx, "UseSkill", p, func(ctx context.Context, i *instance.Instance) error {
		return i.UseSkill(ctx, p.Character, p.Conn, in, seq)
	})
}

// Teleport starts a teleport channel with input seq to the waypoint and answers once it has started; the hand-off comes as a Teleport at its end, or a TeleportCancelled.
func (m *Module) Teleport(ctx context.Context, p Presence, waypoint string, seq uint32) error {
	return m.wait(ctx, "Teleport", p, func(ctx context.Context, i *instance.Instance) error {
		return i.Teleport(ctx, p.Character, p.Conn, waypoint, seq)
	})
}

// SwitchChannel starts a switch to channel n of the player's region with input seq and answers once it has started; the hand-off comes as a Teleport to the same map at its end, its Snapshot naming the channel, or a TeleportCancelled.
func (m *Module) SwitchChannel(ctx context.Context, p Presence, n int, seq uint32) (err error) {
	ctx, call := m.calls.Start(ctx, "SwitchChannel")
	defer call.End(&err)
	return m.svc.SwitchChannel(ctx, p.Character, p.Conn, n, seq)
}

// Channels are the open channels of the player's region and how full each is.
func (m *Module) Channels(ctx context.Context, p Presence) (_ Channels, err error) {
	_, call := m.calls.Start(ctx, "Channels")
	defer call.End(&err)
	got, err := m.svc.Channels(p.Character, p.Conn)
	if err != nil {
		return Channels{}, err
	}
	out := Channels{Cap: got.Cap}
	for _, c := range got.Open {
		out.Open = append(out.Open, ChannelLoad(c))
	}
	return out, nil
}

// Bosses is how each hunting area's field boss stands on the player's region channel, in its areas' order.
func (m *Module) Bosses(ctx context.Context, p Presence) (_ []AreaBoss, err error) {
	ctx, call := m.calls.Start(ctx, "Bosses")
	defer call.End(&err)
	got, err := m.svc.Bosses(ctx, p.Character, p.Conn)
	if err != nil {
		return nil, err
	}
	out := make([]AreaBoss, 0, len(got))
	for _, b := range got {
		out = append(out, AreaBoss(b))
	}
	return out, nil
}

// Promote moves the character to the class the NPC within reach trains and answers once it applies.
func (m *Module) Promote(ctx context.Context, p Presence, npc string, class kernel.Class) error {
	return m.wait(ctx, "Promote", p, func(ctx context.Context, i *instance.Instance) error {
		return i.Promote(ctx, p.Character, p.Conn, npc, class, p.Seq)
	})
}

// Talk sends the character the dialog of an NPC within reach, and answers once it is queued.
func (m *Module) Talk(ctx context.Context, p Presence, npc string) error {
	return m.wait(ctx, "Talk", p, func(ctx context.Context, i *instance.Instance) error {
		return i.Talk(ctx, p.Character, p.Conn, npc, p.Seq)
	})
}

// ShopOpen is the shop of an NPC within reach and what the character may buy back; model.ErrNpcOutOfReach when it stands too far or keeps none.
func (m *Module) ShopOpen(ctx context.Context, p Presence, npc string) (model.ShopOpened, error) {
	return waitFor(m, ctx, "ShopOpen", p, func(ctx context.Context, i *instance.Instance) (model.ShopOpened, error) {
		return i.ShopOpen(ctx, p.Character, p.Conn, npc)
	})
}

// Trade applies one message of the player's about a trade; a confirm that finishes it answers once the swap has applied.
func (m *Module) Trade(ctx context.Context, p Presence, act model.TradeAct) error {
	return m.wait(
		ctx,
		"Trade",
		p,
		func(ctx context.Context, i *instance.Instance) error { return i.Trade(ctx, p.Character, p.Conn, act) },
	)
}

// Held is whether the character offered any of the items in an open trade, which they may not touch until it ends.
func (m *Module) Held(character kernel.CharacterID, items ...kernel.ItemID) bool {
	return m.holds.Any(character, items...)
}

// ShopBuy buys a count of one of the NPC's items, and answers once the character has the items and its gold; an item the NPC doesn't sell is model.ErrNotInStock.
func (m *Module) ShopBuy(ctx context.Context, p Presence, npc, key, template string, quantity int) error {
	return m.wait(ctx, "ShopBuy", p, func(ctx context.Context, i *instance.Instance) error {
		return i.ShopBuy(ctx, p.Character, p.Conn, npc, key, template, quantity)
	})
}

// ShopSell sells whole items to the NPC for a share of their price.
func (m *Module) ShopSell(ctx context.Context, p Presence, npc, key string, items []kernel.ItemID) error {
	return m.wait(ctx, "ShopSell", p, func(ctx context.Context, i *instance.Instance) error {
		return i.ShopSell(ctx, p.Character, p.Conn, npc, key, items)
	})
}

// ShopBuyBack takes back an item the character sold, for what the shop paid.
func (m *Module) ShopBuyBack(ctx context.Context, p Presence, npc, key string, sale uuid.UUID) error {
	return m.wait(ctx, "ShopBuyBack", p, func(ctx context.Context, i *instance.Instance) error {
		return i.ShopBuyBack(ctx, p.Character, p.Conn, npc, key, sale)
	})
}

// MarketSearch is a page of the marketplace's listings, asked of a broker within reach; model.ErrNpcOutOfReach when the NPC stands too far or is no broker.
func (m *Module) MarketSearch(ctx context.Context, p Presence, npc string, s MarketSearch) ([]Listing, error) {
	return waitFor(m, ctx, "MarketSearch", p, func(ctx context.Context, i *instance.Instance) ([]Listing, error) {
		return i.MarketSearch(ctx, p.Character, p.Conn, npc, s)
	})
}

// MarketMine is the character's own listings and what waits at their Collect.
func (m *Module) MarketMine(ctx context.Context, p Presence, npc string) (MarketMine, error) {
	return waitFor(m, ctx, "MarketMine", p, func(ctx context.Context, i *instance.Instance) (MarketMine, error) {
		return i.MarketMine(ctx, p.Character, p.Conn, npc)
	})
}

// MarketList offers an inventory item for a price, and answers once the character has the slots it changed.
func (m *Module) MarketList(
	ctx context.Context,
	p Presence,
	npc, key string,
	item kernel.ItemID,
	quantity int,
	price int64,
) error {
	return m.wait(ctx, "MarketList", p, func(ctx context.Context, i *instance.Instance) error {
		return i.MarketList(ctx, p.Character, p.Conn, npc, key, item, quantity, price)
	})
}

// MarketUnlist takes a listing back, to the inventory or to Collect.
func (m *Module) MarketUnlist(ctx context.Context, p Presence, npc, key string, listing uuid.UUID) error {
	return m.wait(ctx, "MarketUnlist", p, func(ctx context.Context, i *instance.Instance) error {
		return i.MarketUnlist(ctx, p.Character, p.Conn, npc, key, listing)
	})
}

// MarketBuy buys a whole listing, and answers once the character has the item and has paid; the seller is told.
func (m *Module) MarketBuy(ctx context.Context, p Presence, npc, key string, listing uuid.UUID) error {
	return m.wait(ctx, "MarketBuy", p, func(ctx context.Context, i *instance.Instance) error {
		return i.MarketBuy(ctx, p.Character, p.Conn, npc, key, listing)
	})
}

// MarketCollect moves what waits at Collect into the inventory, what fits.
func (m *Module) MarketCollect(ctx context.Context, p Presence, npc, key string) error {
	return m.wait(ctx, "MarketCollect", p, func(ctx context.Context, i *instance.Instance) error {
		return i.MarketCollect(ctx, p.Character, p.Conn, npc, key)
	})
}

// AcceptQuest takes a quest the NPC within reach gives, and answers once it is in the log.
func (m *Module) AcceptQuest(ctx context.Context, p Presence, npc, quest string) error {
	return m.wait(ctx, "AcceptQuest", p, func(ctx context.Context, i *instance.Instance) error {
		return i.AcceptQuest(ctx, p.Character, p.Conn, npc, quest, p.Seq)
	})
}

// AbandonQuest drops an active quest and its progress.
func (m *Module) AbandonQuest(ctx context.Context, p Presence, quest string) error {
	return m.wait(ctx, "AbandonQuest", p, func(ctx context.Context, i *instance.Instance) error {
		return i.AbandonQuest(ctx, p.Character, p.Conn, quest)
	})
}

// HandInQuest hands a ready quest in, and answers once the item module's answer applies.
func (m *Module) HandInQuest(ctx context.Context, p Presence, npc, quest string) error {
	return m.wait(ctx, "HandInQuest", p, func(ctx context.Context, i *instance.Instance) error {
		return i.HandInQuest(ctx, p.Character, p.Conn, npc, quest, p.Seq)
	})
}

// wait is a call that runs on the map the presence is on, and answers once the map has: its span, its metrics and its recovered panic are the call's.
func (m *Module) wait(
	ctx context.Context,
	name string,
	p Presence,
	run func(ctx context.Context, i *instance.Instance) error,
) (err error) {
	ctx, call := m.calls.Start(ctx, name)
	defer call.End(&err)
	return m.svc.Wait(p.Character, p.Conn, func(i *instance.Instance) error { return run(ctx, i) })
}

// post is a call that only posts to the map the presence is on, and is ignored from a connection that doesn't hold the character.
func (m *Module) post(ctx context.Context, name string, p Presence, post func(i *instance.Instance) error) (err error) {
	_, call := m.calls.Start(ctx, name)
	defer call.End(&err)
	return m.svc.Post(p.Character, p.Conn, post)
}

// waitFor is wait for a call with an answer.
func waitFor[T any](
	m *Module,
	ctx context.Context,
	name string,
	p Presence,
	run func(ctx context.Context, i *instance.Instance) (T, error),
) (out T, err error) {
	ctx, call := m.calls.Start(ctx, name)
	defer call.End(&err)
	err = m.svc.Wait(p.Character, p.Conn, func(i *instance.Instance) (err error) {
		out, err = run(ctx, i)
		return err
	})
	return out, err
}

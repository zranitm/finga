// Package world is the world module's facade: the maps, the players on them and each node's stream; its types and kernel errors are the module's contract.
package world

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/google/uuid"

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
	"finga/internal/shared/host"
	"finga/internal/shared/kernel"
	"finga/internal/shared/sim"
	"finga/pkg/hub"
	"finga/pkg/panics"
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
	Join(ctx context.Context, account kernel.AccountID, id kernel.CharacterID, conn string, sink instance.Sink) (model.View, error)
	Leave(ctx context.Context, id kernel.CharacterID, conn string) error
	Drop(ctx context.Context, id kernel.CharacterID, conn string) error
	Offline(ctx context.Context, id kernel.CharacterID, do func(ctx context.Context) error) (bool, error)
	Input(id kernel.CharacterID, conn string, seq uint32, in sim.Input, view uint32) error
	Attack(id kernel.CharacterID, conn string, aim float32, target model.EntityRef) error
	EnterPortal(ctx context.Context, id kernel.CharacterID, conn string, seq uint32) error
	Say(id kernel.CharacterID, conn, name, text string) error
	Equip(ctx context.Context, id kernel.CharacterID, conn, key string, item kernel.ItemID, equipSlot string) error
	Enhance(ctx context.Context, id kernel.CharacterID, conn, npc, key string, item kernel.ItemID, at int) error
	SetLook(ctx context.Context, id kernel.CharacterID, conn, key string, look model.Look) error
	TakeLoot(ctx context.Context, id kernel.CharacterID, conn string, picks []model.Pick, seq uint32) ([]model.PickAnswer, error)
	UseItem(ctx context.Context, id kernel.CharacterID, conn, key string, item kernel.ItemID, template string) error
	Unequip(ctx context.Context, id kernel.CharacterID, conn, key, equipSlot string, toSlot *int) error
	SpendPoints(ctx context.Context, id kernel.CharacterID, conn string, expected int, points gamedata.Stats) error
	ResetPoints(ctx context.Context, id kernel.CharacterID, conn string, expected int) error
	SpendSkillPoints(ctx context.Context, id kernel.CharacterID, conn string, expected int, points map[string]int) error
	ChooseTrait(ctx context.Context, id kernel.CharacterID, conn, skill, trait string) error
	UseSkill(ctx context.Context, id kernel.CharacterID, conn string, use model.SkillUse, seq uint32) error
	Teleport(ctx context.Context, id kernel.CharacterID, conn, waypoint string, seq uint32) error
	SwitchChannel(ctx context.Context, id kernel.CharacterID, conn string, n int, seq uint32) error
	Channels(id kernel.CharacterID, conn string) (model.Channels, error)
	Bosses(ctx context.Context, id kernel.CharacterID, conn string) ([]model.AreaBoss, error)
	Promote(ctx context.Context, id kernel.CharacterID, conn, npc string, class kernel.Class, seq uint32) error
	Talk(ctx context.Context, id kernel.CharacterID, conn, npc string, seq uint32) error
	ShopOpen(ctx context.Context, id kernel.CharacterID, conn, npc string) (model.ShopOpened, error)
	ShopBuy(ctx context.Context, id kernel.CharacterID, conn, npc, key, template string, quantity int) error
	Trade(ctx context.Context, id kernel.CharacterID, conn string, act model.TradeAct) error
	ShopSell(ctx context.Context, id kernel.CharacterID, conn, npc, key string, items []kernel.ItemID) error
	ShopBuyBack(ctx context.Context, id kernel.CharacterID, conn, npc, key string, sale uuid.UUID) error
	MarketSearch(ctx context.Context, id kernel.CharacterID, conn, npc string, s model.MarketSearch) ([]model.Listing, error)
	MarketMine(ctx context.Context, id kernel.CharacterID, conn, npc string) (model.MarketMine, error)
	MarketList(ctx context.Context, id kernel.CharacterID, conn, npc, key string, item kernel.ItemID, quantity int, price int64) error
	MarketUnlist(ctx context.Context, id kernel.CharacterID, conn, npc, key string, listing uuid.UUID) error
	MarketBuy(ctx context.Context, id kernel.CharacterID, conn, npc, key string, listing uuid.UUID) error
	MarketCollect(ctx context.Context, id kernel.CharacterID, conn, npc, key string) error
	AcceptQuest(ctx context.Context, id kernel.CharacterID, conn, npc, quest string, seq uint32) error
	AbandonQuest(ctx context.Context, id kernel.CharacterID, conn, quest string) error
	HandInQuest(ctx context.Context, id kernel.CharacterID, conn, npc, quest string, seq uint32) error
	OpenMatch(ctx context.Context, spec model.MatchSpec) error
	Bots() int
	CanFight(ctx context.Context, id kernel.CharacterID) error
	SetBuild(ctx context.Context, id kernel.CharacterID, b model.Build) error
	Forfeit(ctx context.Context, id kernel.CharacterID, conn string) error
}

// Deps are what the module is built from, the other modules it calls among them.
type Deps struct {
	Module    *host.Module // its logs, panics, tasks, metrics and traces
	Config    config.World
	Data      *gamedata.Data
	ID        string // random per process start: the party copy watches under it
	Character adapter.CharacterModule
	Item      adapter.ItemModule
	Social    adapter.SocialModule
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
		social: adapter.NewSocial(d.Social, rec), equipment: adapter.NewEquipment(d.Item), loot: adapter.NewLoot(d.Item),
		saver: adapter.NewSaver(d.Character), characters: adapter.NewCharacters(d.Character), starter: adapter.NewStarter(d.Item),
	}, nil
}

// New builds the maps and adds their tasks; it refuses a tick rate the movement or an action can't keep to.
func New(_ context.Context, d Deps) (*Module, error) {
	m, cfg, data := d.Module, d.Config, d.Data
	if err := wholeSteps(cfg.TickRateHz, data.Movement().Dt); err != nil {
		return nil, err
	}
	if err := actionsLastATick(data, cfg.TickRateHz, cfg.TickInterval()); err != nil {
		return nil, err
	}
	m.TraceRoots(loot.EntryPoint)
	log, rec := m.Logger, m.Panics
	meters, err := metrics.New(m.Registry(), game.DropReasons())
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
		log.ErrorContext(context.Background(), "a match's outcome found no room to wait; it goes unrated", "match_id", r.Match)
	})
	itemCalls := itemcalls.NewPool(itemcalls.Deps{Observer: meters, Panics: rec}, itemcalls.Options{Workers: cfg.ItemCalls.Workers})
	maps := game.New(game.Deps{
		Data:         data,
		NewRoll:      newRoll,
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
		Traces:       m.Traces(),
		Saver:        others.saver,
		Characters:   others.characters,
		Starter:      others.starter,
		Panics:       rec,
		Logger:       log,
		SaveObserver: meters,
		Channels:     meters,
		Results:      outcomes,
	}, game.Tuning{
		TickInterval: cfg.TickInterval(), CheckpointInterval: cfg.CheckpointInterval, FlushTimeout: cfg.FlushTimeout, BatchMax: cfg.ItemCalls.BatchMax,
		ChannelCap: cfg.Channels.Cap, ChannelIdle: cfg.Channels.Idle,
	})
	m.Task("parties", parties.Run, host.Restartable)
	m.Task("world", maps.Run, host.Vital)
	m.Task("saves", maps.Save, host.Vital)
	m.Task("item calls", itemCalls.Run, host.Vital)
	calls, err := m.Calls(errorTable)
	if err != nil {
		return nil, err
	}
	return &Module{calls: calls, svc: maps, deliver: hub.New[Delivery](deliverQueue), results: outcomes, tickRate: cfg.TickRateHz, holds: held}, nil
}

// wholeSteps refuses a rate whose tick splits a movement step, as the client predicts in whole steps; the rate, unlike the interval, is exact.
func wholeSteps(hz int, dt float64) error {
	steps := 1 / (float64(hz) * dt)
	if steps < 1 || math.Abs(steps-math.Round(steps)) > 1e-9 {
		return fmt.Errorf("tick_rate_hz: a %d Hz tick holds %.3g movement steps of %.4gs; it must hold a whole number", hz, steps, dt)
	}
	return nil
}

// actionsLastATick refuses a tick that outlasts an action: a basic attack or an active skill takes at least a tick, so its points fall inside it.
func actionsLastATick(data *gamedata.Data, hz int, tick time.Duration) error {
	for _, c := range data.Classes() {
		if c.Attack.Length < tick {
			return fmt.Errorf("tick_rate_hz: a %d Hz tick lasts %s, longer than class %s's %s attack; every action must last at least a tick", hz, tick, c.ID, c.Attack.Length)
		}
	}
	for _, s := range data.Skills() {
		stages := s.Stages
		if len(s.Traits) == 2 {
			stages = append(slices.Clone(stages), s.Traits[1].Stage)
		}
		for _, st := range stages {
			if s.Kind == gamedata.Active && st.Length < tick {
				return fmt.Errorf("tick_rate_hz: a %d Hz tick lasts %s, longer than skill %s's %s at %s; every action must last at least a tick", hz, tick, s.ID, st.Length, st.Name)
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
func (m *Module) Offline(ctx context.Context, id kernel.CharacterID, do func(ctx context.Context) error) (ran bool, err error) {
	ctx, call := m.calls.Start(ctx, "Offline")
	defer call.End(&err)
	return m.svc.Offline(ctx, id, do)
}

// Input queues the held keys of input seq, with the view the client last applied.
func (m *Module) Input(ctx context.Context, p Presence, seq uint32, in sim.Input, view uint32) (err error) {
	_, call := m.calls.Start(ctx, "Input")
	defer call.End(&err)
	return m.svc.Input(p.Character, p.Conn, seq, in, view)
}

// Attack queues a basic attack aimed along a yaw, radians from north toward east, at the lock target first (zero for none).
func (m *Module) Attack(ctx context.Context, p Presence, aim float32, target EntityRef) (err error) {
	_, call := m.calls.Start(ctx, "Attack")
	defer call.End(&err)
	return m.svc.Attack(p.Character, p.Conn, aim, model.EntityRef(target))
}

// EnterPortal takes the portal the character stands in.
func (m *Module) EnterPortal(ctx context.Context, p Presence) (err error) {
	_, call := m.calls.Start(ctx, "EnterPortal")
	defer call.End(&err)
	return m.svc.EnterPortal(ctx, p.Character, p.Conn, p.Seq)
}

// Say is a map chat line for everyone on the map.
func (m *Module) Say(ctx context.Context, p Presence, name, text string) (err error) {
	_, call := m.calls.Start(ctx, "Say")
	defer call.End(&err)
	return m.svc.Say(p.Character, p.Conn, name, text)
}

// Equip wears an item and answers once its stats apply.
func (m *Module) Equip(ctx context.Context, p Presence, key string, item kernel.ItemID, equipSlot string) (err error) {
	ctx, call := m.calls.Start(ctx, "Equip")
	defer call.End(&err)
	return m.svc.Equip(ctx, p.Character, p.Conn, key, item, equipSlot)
}

// Enhance tries once to raise a weapon at the blacksmith within reach and answers once the result applies: the slots, the stats, the gold and the outcome come on the world's stream.
func (m *Module) Enhance(ctx context.Context, p Presence, npc, key string, item kernel.ItemID, at int) (err error) {
	ctx, call := m.calls.Start(ctx, "Enhance")
	defer call.End(&err)
	return m.svc.Enhance(ctx, p.Character, p.Conn, npc, key, item, at)
}

// SetLook wears a look and answers once everyone sees it.
func (m *Module) SetLook(ctx context.Context, p Presence, key string, look Look) (err error) {
	ctx, call := m.calls.Start(ctx, "SetLook")
	defer call.End(&err)
	return m.svc.SetLook(ctx, p.Character, p.Conn, key, model.Look(look))
}

// TakeLoot takes picked items from the player's own pouches within reach, and answers each pick once the item module did: taken, or refused with the rule's error.
func (m *Module) TakeLoot(ctx context.Context, p Presence, picks []Pick) (_ []PickAnswer, err error) {
	ctx, call := m.calls.Start(ctx, "TakeLoot")
	defer call.End(&err)
	in := make([]model.Pick, len(picks))
	for k, pk := range picks {
		in[k] = model.Pick(pk)
	}
	answers, err := m.svc.TakeLoot(ctx, p.Character, p.Conn, in, p.Seq)
	if err != nil {
		return nil, err
	}
	out := make([]PickAnswer, len(answers))
	for k, a := range answers {
		out[k] = PickAnswer{Pick: Pick(a.Pick), Err: errorTable.Kernel(a.Err)}
	}
	return out, nil
}

// UseItem drinks a potion and answers once its HP applies.
func (m *Module) UseItem(ctx context.Context, p Presence, key string, item kernel.ItemID, template string) (err error) {
	ctx, call := m.calls.Start(ctx, "UseItem")
	defer call.End(&err)
	return m.svc.UseItem(ctx, p.Character, p.Conn, key, item, template)
}

// Unequip puts a worn item back in the Equip tab, at toSlot if set, and answers once the stats apply.
func (m *Module) Unequip(ctx context.Context, p Presence, key, equipSlot string, toSlot *int) (err error) {
	ctx, call := m.calls.Start(ctx, "Unequip")
	defer call.End(&err)
	return m.svc.Unequip(ctx, p.Character, p.Conn, key, equipSlot, toSlot)
}

// SpendPoints adds unspent points to the stats, if expected are unspent, and answers once the new stats apply.
func (m *Module) SpendPoints(ctx context.Context, p Presence, expected int, points gamedata.Stats) (err error) {
	ctx, call := m.calls.Start(ctx, "SpendPoints")
	defer call.End(&err)
	return m.svc.SpendPoints(ctx, p.Character, p.Conn, expected, points)
}

// ResetPoints returns every spent point to unspent with the free reset, if expected are unspent, and answers once the new stats apply.
func (m *Module) ResetPoints(ctx context.Context, p Presence, expected int) (err error) {
	ctx, call := m.calls.Start(ctx, "ResetPoints")
	defer call.End(&err)
	return m.svc.ResetPoints(ctx, p.Character, p.Conn, expected)
}

// SpendSkillPoints invests unspent skill points, if expected are unspent, and answers once the new sheet applies.
func (m *Module) SpendSkillPoints(ctx context.Context, p Presence, expected int, points map[string]int) (err error) {
	ctx, call := m.calls.Start(ctx, "SpendSkillPoints")
	defer call.End(&err)
	return m.svc.SpendSkillPoints(ctx, p.Character, p.Conn, expected, points)
}

// ChooseTrait sets the trait a skill is used with, out of combat, and answers once the new sheet applies.
func (m *Module) ChooseTrait(ctx context.Context, p Presence, skill, trait string) (err error) {
	ctx, call := m.calls.Start(ctx, "ChooseTrait")
	defer call.End(&err)
	return m.svc.ChooseTrait(ctx, p.Character, p.Conn, skill, trait)
}

// UseSkill uses an active skill pressed during input seq, and answers once the tick resolves it.
func (m *Module) UseSkill(ctx context.Context, p Presence, use SkillUse, seq uint32) (err error) {
	ctx, call := m.calls.Start(ctx, "UseSkill")
	defer call.End(&err)
	in := model.SkillUse{Skill: use.Skill, Root: use.Root, Aim: use.Aim, Target: model.EntityRef(use.Target), Way: use.Way}
	return m.svc.UseSkill(ctx, p.Character, p.Conn, in, seq)
}

// Teleport starts a teleport channel with input seq to the waypoint and answers once it has started; the hand-off comes as a Teleport at its end, or a TeleportCancelled.
func (m *Module) Teleport(ctx context.Context, p Presence, waypoint string, seq uint32) (err error) {
	ctx, call := m.calls.Start(ctx, "Teleport")
	defer call.End(&err)
	return m.svc.Teleport(ctx, p.Character, p.Conn, waypoint, seq)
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
func (m *Module) Promote(ctx context.Context, p Presence, npc string, class kernel.Class) (err error) {
	ctx, call := m.calls.Start(ctx, "Promote")
	defer call.End(&err)
	return m.svc.Promote(ctx, p.Character, p.Conn, npc, class, p.Seq)
}

// Talk sends the character the dialog of an NPC within reach, and answers once it is queued.
func (m *Module) Talk(ctx context.Context, p Presence, npc string) (err error) {
	ctx, call := m.calls.Start(ctx, "Talk")
	defer call.End(&err)
	return m.svc.Talk(ctx, p.Character, p.Conn, npc, p.Seq)
}

// ShopOpen is the shop of an NPC within reach and what the character may buy back; model.ErrNpcOutOfReach when it stands too far or keeps none.
func (m *Module) ShopOpen(ctx context.Context, p Presence, npc string) (_ model.ShopOpened, err error) {
	ctx, call := m.calls.Start(ctx, "ShopOpen")
	defer call.End(&err)
	return m.svc.ShopOpen(ctx, p.Character, p.Conn, npc)
}

// Trade applies one message of the player's about a trade; a confirm that finishes it answers once the swap has applied.
func (m *Module) Trade(ctx context.Context, p Presence, act model.TradeAct) (err error) {
	ctx, call := m.calls.Start(ctx, "Trade")
	defer call.End(&err)
	return m.svc.Trade(ctx, p.Character, p.Conn, act)
}

// Held is whether the character offered any of the items in an open trade, which they may not touch until it ends.
func (m *Module) Held(character kernel.CharacterID, items ...kernel.ItemID) bool {
	return m.holds.Any(character, items...)
}

// ShopBuy buys a count of one of the NPC's items, and answers once the character has the items and its gold; an item the NPC doesn't sell is model.ErrNotInStock.
func (m *Module) ShopBuy(ctx context.Context, p Presence, npc, key, template string, quantity int) (err error) {
	ctx, call := m.calls.Start(ctx, "ShopBuy")
	defer call.End(&err)
	return m.svc.ShopBuy(ctx, p.Character, p.Conn, npc, key, template, quantity)
}

// ShopSell sells whole items to the NPC for a share of their price.
func (m *Module) ShopSell(ctx context.Context, p Presence, npc, key string, items []kernel.ItemID) (err error) {
	ctx, call := m.calls.Start(ctx, "ShopSell")
	defer call.End(&err)
	return m.svc.ShopSell(ctx, p.Character, p.Conn, npc, key, items)
}

// ShopBuyBack takes back an item the character sold, for what the shop paid.
func (m *Module) ShopBuyBack(ctx context.Context, p Presence, npc, key string, sale uuid.UUID) (err error) {
	ctx, call := m.calls.Start(ctx, "ShopBuyBack")
	defer call.End(&err)
	return m.svc.ShopBuyBack(ctx, p.Character, p.Conn, npc, key, sale)
}

// MarketSearch is a page of the marketplace's listings, asked of a broker within reach; model.ErrNpcOutOfReach when the NPC stands too far or is no broker.
func (m *Module) MarketSearch(ctx context.Context, p Presence, npc string, s MarketSearch) (_ []Listing, err error) {
	ctx, call := m.calls.Start(ctx, "MarketSearch")
	defer call.End(&err)
	return m.svc.MarketSearch(ctx, p.Character, p.Conn, npc, s)
}

// MarketMine is the character's own listings and what waits at their Collect.
func (m *Module) MarketMine(ctx context.Context, p Presence, npc string) (_ MarketMine, err error) {
	ctx, call := m.calls.Start(ctx, "MarketMine")
	defer call.End(&err)
	return m.svc.MarketMine(ctx, p.Character, p.Conn, npc)
}

// MarketList offers an inventory item for a price, and answers once the character has the slots it changed.
func (m *Module) MarketList(ctx context.Context, p Presence, npc, key string, item kernel.ItemID, quantity int, price int64) (err error) {
	ctx, call := m.calls.Start(ctx, "MarketList")
	defer call.End(&err)
	return m.svc.MarketList(ctx, p.Character, p.Conn, npc, key, item, quantity, price)
}

// MarketUnlist takes a listing back, to the inventory or to Collect.
func (m *Module) MarketUnlist(ctx context.Context, p Presence, npc, key string, listing uuid.UUID) (err error) {
	ctx, call := m.calls.Start(ctx, "MarketUnlist")
	defer call.End(&err)
	return m.svc.MarketUnlist(ctx, p.Character, p.Conn, npc, key, listing)
}

// MarketBuy buys a whole listing, and answers once the character has the item and has paid; the seller is told.
func (m *Module) MarketBuy(ctx context.Context, p Presence, npc, key string, listing uuid.UUID) (err error) {
	ctx, call := m.calls.Start(ctx, "MarketBuy")
	defer call.End(&err)
	return m.svc.MarketBuy(ctx, p.Character, p.Conn, npc, key, listing)
}

// MarketCollect moves what waits at Collect into the inventory, what fits.
func (m *Module) MarketCollect(ctx context.Context, p Presence, npc, key string) (err error) {
	ctx, call := m.calls.Start(ctx, "MarketCollect")
	defer call.End(&err)
	return m.svc.MarketCollect(ctx, p.Character, p.Conn, npc, key)
}

// AcceptQuest takes a quest the NPC within reach gives, and answers once it is in the log.
func (m *Module) AcceptQuest(ctx context.Context, p Presence, npc, quest string) (err error) {
	ctx, call := m.calls.Start(ctx, "AcceptQuest")
	defer call.End(&err)
	return m.svc.AcceptQuest(ctx, p.Character, p.Conn, npc, quest, p.Seq)
}

// AbandonQuest drops an active quest and its progress.
func (m *Module) AbandonQuest(ctx context.Context, p Presence, quest string) (err error) {
	ctx, call := m.calls.Start(ctx, "AbandonQuest")
	defer call.End(&err)
	return m.svc.AbandonQuest(ctx, p.Character, p.Conn, quest)
}

// HandInQuest hands a ready quest in, and answers once the item module's answer applies.
func (m *Module) HandInQuest(ctx context.Context, p Presence, npc, quest string) (err error) {
	ctx, call := m.calls.Start(ctx, "HandInQuest")
	defer call.End(&err)
	return m.svc.HandInQuest(ctx, p.Character, p.Conn, npc, quest, p.Seq)
}

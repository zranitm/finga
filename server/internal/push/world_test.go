package push

import (
	"go/token"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	"finga/internal/application/world"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/internal/model/progression"
	"finga/internal/model/sim"
	"finga/pkg/copytest"
	"finga/pkg/wsconn"
)

// worldEnums take a valid value of their own, as an unknown one reads as the zero one; the maps between them have their own tests.
var worldEnums = map[reflect.Type]any{
	reflect.TypeFor[world.LootKind]():           world.LootLeft,
	reflect.TypeFor[world.PouchKind]():          world.PouchBox,
	reflect.TypeFor[world.QuestChange]():        world.QuestHandedIn,
	reflect.TypeFor[world.QuestStatus]():        world.QuestFinished,
	reflect.TypeFor[world.OfferState]():         world.OfferUnmet, // so the conditions it lacks go too
	reflect.TypeFor[world.ConditionKind]():      world.ConditionSkill,
	reflect.TypeFor[world.MobPose]():            world.Down,
	reflect.TypeFor[world.TeleportCancel]():     world.TeleportHit,
	reflect.TypeFor[world.MatchPhase]():         world.PhaseResult,
	reflect.TypeFor[world.PieceCause]():         world.PieceFromFeat,
	reflect.TypeFor[world.TradeRefusalReason](): world.RefusedNotEnoughGold,
}

// enumMapped is why an enum's value is no copy: the wire's enum is numbered by its own.
const enumMapped = "the enum's own map: TestEachWorldEnumKeepsItsName"

// named adds to m the renames of every field of in the wire message out names by another case (HP, Hp), at any depth, so a row names only the real differences.
func named[In, Out any](m copytest.Match) copytest.Match {
	var walk func(in, out reflect.Type, inPath, outPath string)
	walk = func(in, out reflect.Type, inPath, outPath string) {
		for in.Kind() == reflect.Pointer || in.Kind() == reflect.Slice {
			in = in.Elem()
		}
		for out.Kind() == reflect.Pointer || out.Kind() == reflect.Slice {
			out = out.Elem()
		}
		if in.Kind() != reflect.Struct || out.Kind() != reflect.Struct {
			return
		}
		for f := range in.Fields() {
			if !f.IsExported() {
				continue
			}
			ip := join(inPath, f.Name)
			if _, skipped := m.Skip[ip]; skipped {
				continue
			}
			if f.Anonymous && f.Type.Kind() == reflect.Struct { // an embedded struct's fields lie in its parent
				walk(f.Type, out, inPath, outPath)
				continue
			}
			if f.Name == "State" &&
				f.Type == reflect.TypeFor[sim.State]() { // the movement state lies flat in the wire's view
				m.Renames[ip] = outPath
				walk(f.Type, out, ip, outPath)
				continue
			}
			g, ok := out.FieldByNameFunc(
				func(n string) bool { return token.IsExported(n) && strings.EqualFold(n, f.Name) },
			)
			if !ok {
				continue
			}
			op := join(outPath, g.Name)
			if r, set := m.Renames[ip]; set {
				op = r
			}
			ft := f.Type
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if _, isEnum := worldEnums[ft]; isEnum {
				m.Skip[ip], m.Computed[op] = enumMapped, enumMapped
				continue
			}
			if _, set := m.Renames[ip]; !set && ip != op {
				m.Renames[ip] = op
			}
			walk(f.Type, g.Type, ip, op)
		}
	}
	walk(reflect.TypeFor[In](), reflect.TypeFor[Out](), "", "")
	return m
}

func join(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

// match is a Match with its maps made, so a row adds to them.
func match() copytest.Match {
	return copytest.Match{
		Renames:  map[string]string{},
		Skip:     map[string]string{},
		Computed: map[string]string{},
		Enums:    worldEnums,
	}
}

// with adds renames, skips or computed paths to a map of a Match.
func with(m map[string]string, add map[string]string) map[string]string {
	maps.Copy(m, add)
	return m
}

// Each event reaches the client as its message, with every value the world sent where the wire's own name for it says.
func TestEveryPushedEventKeepsItsValues(t *testing.T) {
	const ref = "a ref names a player or a mob, and the wire one string for either: TestADamageRefNamesItsMob"
	levelUpRows := func(from string) copytest.Match {
		m := sheetMatch(match(), "Sheet", "Sheet")
		m.Computed["Energy"] = "a level-up's energy comes with the frames"
		return m
	}
	const lock = "a lock names a player or a mob, or none: TestASkillsLockNamesItsMobOrNothing"
	for name, diff := range map[string]func() []string{
		"AreaEntered": func() []string {
			m := match()
			with(m.Renames, map[string]string{"FieldBoss.Mob": "FieldBoss.MobId", "FieldBossGone.Mob": "FieldBossGone.MobId", "FieldBossGone.BackIn": "FieldBossGone.BackInMs"})
			return named[world.AreaEntered, clientv1.AreaEntered](m).Diff(areaEntered)
		},
		"Died": func() []string {
			m := match()
			m.Renames["ID"] = "CharacterId"
			return named[world.Died, clientv1.Died](m).Diff(died)
		},
		"Respawned": func() []string {
			m := match()
			m.Renames["ID"] = "CharacterId"
			return named[world.Respawned, clientv1.Respawned](m).Diff(respawned)
		},
		"ExpGained": func() []string { return named[world.ExpGained, clientv1.ExpGained](match()).Diff(expGained) },
		"SkillUsed": func() []string {
			m := match()
			m.Skip["Target.Player"], m.Skip["Target.Mob"], m.Computed["Target"] = lock, lock, lock
			return named[world.SkillUsed, clientv1.SkillUsed](m).Diff(skillUsed)
		},
		"AttackUsed": func() []string {
			m := match()
			m.Renames["Length"] = "LengthTicks"
			return named[world.AttackUsed, clientv1.AttackUsed](m).Diff(attackUsed)
		},
		"MobAttacked": func() []string {
			return named[world.MobAttacked, clientv1.MobAttacked](match()).Diff(mobAttacked)
		},
		"PiecesAdded": func() []string {
			m := match()
			m.Renames["Pieces"] = "Pieces.Id"
			m.Skip["Cause"] = "each piece names it: TestPiecesAddedNamesEachPieceAndItsCause"
			m.Computed["Pieces.Cause"] = "the cause's name: TestPiecesAddedNamesEachPieceAndItsCause"
			return named[world.PiecesAdded, clientv1.PiecesAdded](m).Diff(piecesAdded)
		},
		"WalletChanged": func() []string {
			m := match()
			m.Renames["Balance"] = "Gold"
			return named[world.WalletChanged, clientv1.WalletChanged](m).Diff(walletChanged)
		},
		"Enhanced": func() []string {
			m := match()
			m.Renames["Item"] = "ItemId"
			m.Skip["Result"], m.Computed["Result"] = enumMapped, enumMapped // by name: TestEnhancedResultsReachTheClientByName
			return named[world.Enhanced, clientv1.Enhanced](m).Diff(enhanced)
		},
		"TradeInvited": func() []string {
			m := match()
			m.Renames["Trade"], m.Renames["From"], m.Renames["Name"], m.Renames["Expires"] = "TradeId", "FromId", "FromName", "ExpiresTick"
			return named[world.TradeInvited, clientv1.TradeInvited](m).Diff(tradeInvited)
		},
		"TradeState": func() []string {
			m := match()
			with(m.Renames, map[string]string{"Trade": "TradeId", "Sides.Character": "Sides.CharacterId", "Sides.Items.ID": "Sides.Items.ItemId", "Refused.Character": "Refused.CharacterId"})
			m.Skip["Refused.Reason"], m.Computed["Refused.Reason"] = enumMapped, enumMapped // by name: TestTradeRefusalsReachTheClientByName
			for f, w := range map[string]string{"STR": "Str", "DEX": "Dex", "INT": "Int", "AGI": "Agi", "VIT": "Vit", "MaxHP": "MaxHp", "HPRegen": "HpRegen"} {
				m.Renames["Sides.Items.Stats."+f] = "Sides.Items.Stats." + w
			}
			for _, f := range []string{"Sides.Items.Tab", "Sides.Items.Slot"} {
				m.Computed[f] = "an offered item sits in no slot"
			}
			return named[world.TradeState, clientv1.TradeState](m).Diff(tradeState)
		},
		"TradeEnded": func() []string {
			m := match()
			m.Renames["Trade"] = "TradeId"
			m.Skip["Reason"], m.Computed["Reason"] = enumMapped, enumMapped // by name: TestTradeEndsReachTheClientByName
			return named[world.TradeEnded, clientv1.TradeEnded](m).Diff(tradeEnded)
		},
		"MarketSold": func() []string {
			m := match()
			m.Renames["Balance"] = "Gold"
			return named[world.MarketSold, clientv1.MarketSold](m).Diff(marketSold)
		},
		"Loot": func() []string {
			m := match()
			with(m.Renames, map[string]string{"Pouch": "PouchId", "Owner": "OwnerId", "Items": "Items"})
			return named[world.Loot, clientv1.Loot](m).Diff(loot)
		},
		"InventoryChanged": func() []string {
			m := match()
			with(m.Renames, map[string]string{"Slots.Item.ID": "Slots.Item.ItemId", "Equipment.Slot": "Equipment.EquipSlot", "Equipment.Item.ID": "Equipment.Item.ItemId", "Slots.Item.Template": "Slots.Item.Template"})
			with(m.Computed, map[string]string{
				"Slots.Item.Tab": "the slot's own tab: TestAnItemNamesTheSlotItSitsIn", "Slots.Item.Slot": "the slot's own index: TestAnItemNamesTheSlotItSitsIn",
				"Equipment.Item.Tab": "a worn item is in no tab: TestAnItemNamesTheSlotItSitsIn", "Equipment.Item.Slot": "a worn item is in no tab: TestAnItemNamesTheSlotItSitsIn",
			})
			return named[world.InventoryChanged, clientv1.InventoryChanged](m).Diff(inventoryChanged)
		},
		"NpcDialog": func() []string {
			m := match()
			with(m.Renames, map[string]string{"NPC": "NpcId", "Gives.Quest": "Gives.QuestId", "Takes.Quest": "Takes.QuestId", "Promotion.Conditions.ID": "Promotion.Conditions.Id"})
			return named[world.NpcDialog, clientv1.NpcDialog](m).Diff(npcDialog)
		},
		"LevelUp": func() []string {
			return named[world.LevelUp, clientv1.CharacterView](levelUpRows("")).Diff(func(p world.LevelUp) *clientv1.CharacterView { return levelUp(p).Character })
		},
		"Promoted": func() []string {
			return named[world.LevelUp, clientv1.CharacterView](levelUpRows("")).Diff(func(p world.LevelUp) *clientv1.CharacterView { return promoted(world.Promoted(p)).Character })
		},
		"StatsChanged": func() []string {
			m := sheetMatch(match(), "Sheet", "Sheet")
			m.Skip["Timers"] = "time left at now, as the Welcome's: TestARetimeCarriesEachTimersTimeLeft"
			m.Computed["Timers"] = "time left at now: TestARetimeCarriesEachTimersTimeLeft"
			return named[world.StatsChanged, clientv1.StatsChanged](m).Diff(statsChanged)
		},
		"QuestChanged": func() []string {
			m := match()
			with(m.Renames, map[string]string{"ID": "Quest.QuestId", "Quest.Progress": "Quest.Progress", "Quest.TimesFinished": "Quest.TimesFinished"})
			m.Skip["Quest.Status"], m.Computed["Quest.Status"] = enumMapped, enumMapped
			return named[world.QuestChanged, clientv1.QuestChanged](m).Diff(questChanged)
		},
		"Teleport": func() []string { return named[world.Teleport, clientv1.MapChange](match()).Diff(teleport) },
		"TeleportCancelled": func() []string {
			return named[world.TeleportCancelled, clientv1.TeleportCancelled](match()).Diff(teleportCancelled)
		},
		"PartySpots": func() []string {
			m := match()
			m.Renames["Spots.ID"] = "Spots.CharacterId"
			return named[world.PartySpots, clientv1.PartySpots](m).Diff(partySpots)
		},
		"WaypointFound": func() []string {
			return named[world.WaypointFound, clientv1.WaypointFound](match()).Diff(waypointFound)
		},
		"ArenaBar": func() []string {
			m := match()
			m.Renames["Bar"] = "SkillBar"
			return named[world.ArenaBar, clientv1.ArenaBar](m).Diff(arenaBar)
		},
		"Explored": func() []string { return named[world.Explored, clientv1.Explored](match()).Diff(explored) },
		"MatchState": func() []string {
			m := match()
			with(m.Renames, map[string]string{"EndsIn": "EndsInMs", "Sides.ID": "Sides.Fighters.Id", "Sides.Name": "Sides.Fighters.Name", "Sides.Class": "Sides.Fighters.Class", "Sides.Bot": "Sides.Fighters.Bot", "Sides.Away": "Sides.Fighters.Away"})
			const battle = "a battle's or a round match's own: TestAMatchStateNamesAScoreOrWinsByItsKind"
			with(m.Skip, map[string]string{"Battle": battle, "Score": battle, "Points": battle, "Wins": battle})
			with(m.Computed, map[string]string{"Score": battle, "Points.Id": battle, "Points.Holder": battle, "Points.Progress": battle, "Points.Contested": battle, "Wins": battle})
			return named[world.MatchState, clientv1.MatchState](m).Diff(matchState)
		},
		"Chat": func() []string {
			m := match()
			m.Computed["Channel"] = "the world's lines are map lines: TestAWorldChatLineIsAMapLine"
			return named[world.Chat, clientv1.ChatMessage](m).Diff(chat)
		},
		"FieldBoss": func() []string {
			m := match()
			m.Renames["Mob"] = "MobId"
			return named[world.FieldBoss, clientv1.FieldBoss](m).Diff(fieldBoss)
		},
		"FieldBossGone": func() []string {
			m := match()
			with(m.Renames, map[string]string{"Mob": "MobId", "BackIn": "BackInMs"})
			return named[world.FieldBossGone, clientv1.FieldBossGone](m).Diff(bossGone)
		},
		"Snapshot": func() []string {
			m := match()
			with(m.Skip, map[string]string{"MapID": "the join or the teleport names the map", "Players.Look.Revision": "the revision stays on the server"})
			with(m.Renames, map[string]string{"Players.WeaponEnhancement": "Players.Look.WeaponEnhancement", "FieldBoss.Mob": "FieldBoss.MobId", "FieldBossGone.Mob": "FieldBossGone.MobId", "FieldBossGone.BackIn": "FieldBossGone.BackInMs", "Pouches.GoneIn": "Pouches.GoneInMs", "Pouches.Items.ID": "Pouches.Items.Item"})
			m.Skip["Own"] = "the joiner's own view is in Players whole: the state only it reads is in OwnState"
			ownStateTo(m, "Own.", "OwnState.")
			ownStateOf(m, "Players.")
			return named[world.Snapshot, clientv1.Snapshot](m).Diff(snapshot)
		},
		"Damage": func() []string {
			m := match()
			with(m.Skip, map[string]string{"Source.Player": ref, "Source.Mob": ref, "Target.Player": ref, "Target.Mob": ref})
			with(m.Computed, map[string]string{"Source": ref, "Target": ref})
			m.Renames["Status"], m.Renames["Shielded"] = "StatusId", "Shielded"
			return named[world.Damage, clientv1.Damage](m).Diff(damage)
		},
	} {
		if got := diff(); len(got) > 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// A ref names a mob when it names no player.
func TestADamageRefNamesItsMob(t *testing.T) {
	player := kernel.NewCharacterID()
	if d := damage(
		world.Damage{Source: world.EntityRef{Player: player}, Target: world.EntityRef{Mob: 7}, Amount: 3},
	); d.Source != "p:"+player.String() ||
		d.Target != "m:7" {
		t.Fatalf("damage %+v", d)
	}
	if d := damage(
		world.Damage{Source: world.EntityRef{Mob: 9}, Target: world.EntityRef{Player: player}, Amount: 5},
	); d.Source != "m:9" ||
		d.Target != "p:"+player.String() {
		t.Fatalf("a mob's hit %+v", d)
	}
}

// A map's event is sent as the client's own message, which a connection writes as it is.
func TestTheWorldSendsTheClientsMessages(t *testing.T) {
	if _, ok := msg(world.Damage{}).(*clientv1.Damage); !ok {
		t.Errorf("Damage sent %T", msg(world.Damage{}))
	}
	if _, ok := msg(world.AreaEntered{}).(*clientv1.AreaEntered); !ok {
		t.Errorf("AreaEntered sent %T", msg(world.AreaEntered{}))
	}
}

// msg is the client's message of a map's event.
func msg(event any) any {
	m, err := worldMessage(NewCache(), event)
	if err != nil {
		panic(err)
	}
	return m
}

// Each event is the client's message with the values the wire names by their own, which a field's copy alone wouldn't show.
func TestEachEventIsTheMessageTheClientReads(t *testing.T) {
	p1 := kernel.NewCharacterID()
	for name, c := range map[string]struct {
		got  any
		want proto.Message
	}{
		"an area with a boss up": {
			msg(world.AreaEntered{Area: "oasis", FieldBoss: &world.FieldBoss{Mob: 9, Type: "king_slime"}}),
			&clientv1.AreaEntered{Area: "oasis", FieldBoss: &clientv1.FieldBoss{MobId: 9, Type: "king_slime"}},
		},
		"an area with a boss beaten": {
			msg(world.AreaEntered{
				Area:          "oasis",
				FieldBossGone: &world.FieldBossGone{Mob: 9, Type: "king_slime", BackIn: 120 * time.Second},
			}),
			&clientv1.AreaEntered{
				Area:          "oasis",
				FieldBossGone: &clientv1.FieldBossGone{MobId: 9, Type: "king_slime", BackInMs: 120000},
			},
		},
		"a player falling": {
			msg(world.Died{ID: p1, X: 1, Y: 2, Z: 3}),
			&clientv1.Died{CharacterId: p1.String(), X: 1, Y: 2, Z: 3},
		},
		"a skill with a lock and a trait": {
			msg(world.SkillUsed{
				Caster: p1,
				Skill:  "strike",
				Stage:  2,
				Trait:  "concussion",
				Aim:    -1.5,
				Target: world.EntityRef{Mob: 7},
			}),
			&clientv1.SkillUsed{
				Caster: p1.String(),
				Skill:  "strike",
				Stage:  2,
				Trait:  "concussion",
				Aim:    -1.5,
				Target: "m:7",
			},
		},
		"a skill with no lock names no ref, not m:0": {
			msg(world.SkillUsed{Caster: p1, Skill: "war_cry"}),
			&clientv1.SkillUsed{Caster: p1.String(), Skill: "war_cry"},
		},
		"a basic attack": {
			msg(world.AttackUsed{Attacker: p1, Length: 18, Aim: 1.5}),
			&clientv1.AttackUsed{Attacker: p1.String(), LengthTicks: 18, Aim: 1.5},
		},
		"a mob's attack": {
			msg(world.MobAttacked{Mob: 7, Attack: 1, Yaw: -1.5, ToX: 13.625, ToY: 0.5, ToZ: 3.25}),
			&clientv1.MobAttacked{Mob: 7, Attack: 1, Yaw: -1.5, ToX: 13.625, ToY: 0.5, ToZ: 3.25},
		},
		"a respawn": {
			msg(world.Respawned{ID: p1, MapID: "town", X: 13, Z: 2, Yaw: 1.5, HP: 102}),
			&clientv1.Respawned{CharacterId: p1.String(), MapId: "town", X: 13, Z: 2, Yaw: 1.5, Hp: 102},
		},
		"experience": {
			msg(world.ExpGained{Amount: 5, Exp: 15}),
			&clientv1.ExpGained{Amount: 5, Exp: 15},
		},
		"a blow of a player": {
			msg(world.Damage{
				Source: world.EntityRef{Player: p1},
				Target: world.EntityRef{Mob: 7},
				Amount: 21,
				Crit:   true,
				Miss:   true,
			}),
			&clientv1.Damage{Source: "p:" + p1.String(), Target: "m:7", Amount: 21, Crit: true, Miss: true},
		},
		"a blow of a mob with a status": {
			msg(world.Damage{
				Source:   world.EntityRef{Mob: 7},
				Target:   world.EntityRef{Player: p1},
				Amount:   4,
				Status:   "poison",
				Shielded: 3,
			}),
			&clientv1.Damage{Source: "m:7", Target: "p:" + p1.String(), Amount: 4, StatusId: "poison", Shielded: 3},
		},
	} {
		if m, ok := c.got.(proto.Message); !ok || !proto.Equal(m, c.want) {
			t.Errorf("%s: sent %v, want %v", name, c.got, c.want)
		}
	}
}

// busyHit is a blow in a crowded camp.
var busyHit = world.Damage{
	Source: world.EntityRef{Mob: 7},
	Target: world.EntityRef{Player: kernel.NewCharacterID()},
	Amount: 21,
	Crit:   true,
}

// A blow is made once, on the map's tick, as it goes out.
func BenchmarkADamageMadeOnTheTick(b *testing.B) {
	for b.Loop() {
		_ = msg(busyHit)
	}
}

// A blow made for each of fifty watchers, as a connection did before the map made it.
func BenchmarkADamageMadeForFiftyWatchers(b *testing.B) {
	for b.Loop() {
		for range 50 {
			_ = msg(busyHit)
		}
	}
}

// A skill's lock names its player, else its mob, and no lock stays none rather than mob 0.
func TestASkillsLockNamesItsMobOrNothing(t *testing.T) {
	player := kernel.NewCharacterID()
	for _, c := range []struct {
		lock world.EntityRef
		want string
	}{
		{world.EntityRef{}, ""},
		{world.EntityRef{Mob: 7}, "m:7"},
		{world.EntityRef{Player: player}, "p:" + player.String()},
	} {
		if got := skillUsed(world.SkillUsed{Caster: player, Skill: "strike", Target: c.lock}).Target; got != c.want {
			t.Errorf("lock %+v went out as %q, want %q", c.lock, got, c.want)
		}
	}
}

// An item in a changed slot names that slot's tab and index; a worn one names none.
func TestAnItemNamesTheSlotItSitsIn(t *testing.T) {
	changed := inventoryChanged(world.InventoryChanged{
		Slots: []world.Slot{
			{Tab: "use", Slot: 4, Item: &world.SlotItem{Template: "red_potion", Quantity: 3}},
			{Tab: "equip", Slot: 7, Item: &world.SlotItem{Template: "knight_sword", Quantity: 1}},
		},
		Equipment: []world.EquipSlot{{Slot: "weapon", Item: &world.SlotItem{Template: "wooden_sword", Quantity: 1}}},
	})
	if len(changed.Slots) != 2 || len(changed.Equipment) != 1 {
		t.Fatalf("became %+v", changed)
	}
	for _, s := range changed.Slots {
		if s.Item.Tab != s.Tab || s.Item.Slot != s.Slot {
			t.Errorf("the item in %s %d names %s %d", s.Tab, s.Slot, s.Item.Tab, s.Item.Slot)
		}
	}
	if w := changed.Equipment[0].Item; w.Tab != "" || w.Slot != 0 {
		t.Errorf("a worn item names %s %d", w.Tab, w.Slot)
	}
}

// An offer the player may take carries no conditions, as world.v1 left them unset.
func TestOnlyAnUnmetOfferNamesItsConditions(t *testing.T) {
	d := npcDialog(world.NpcDialog{NPC: "elder", Gives: []world.QuestOffer{
		{Quest: "rats", State: world.OfferAvailable, Unmet: world.Unmet{Level: 9}},
		{Quest: "wolves", State: world.OfferUnmet, Unmet: world.Unmet{Level: 9, Class: "warrior"}},
	}})
	if u := d.Gives[1].Unmet; d.Gives[0].Unmet != nil || u.Level != 9 || u.Class != "warrior" {
		t.Fatalf("offers %+v", d.Gives)
	}
}

// A trainer's promotion names each condition by its kind, as the client words it.
func TestEachPromotionConditionKeepsItsKind(t *testing.T) {
	d := npcDialog(
		world.NpcDialog{NPC: "trainer", Promotion: &world.PromotionOffer{Class: "knight", Conditions: []world.Condition{
			{Kind: world.ConditionLevel, Need: 10, Have: 3},
			{Kind: world.ConditionStat, ID: "str", Need: 20, Have: 12},
			{Kind: world.ConditionSkill, ID: "strike", Need: 5, Have: 5},
			{Kind: world.ConditionQuest, ID: "slime_cleanup", Need: 1, Have: 0},
		}}},
	)
	if d.Promotion == nil || d.Promotion.Class != "knight" || len(d.Promotion.Conditions) != 4 {
		t.Fatalf("got %+v, want knight with four conditions", d.Promotion)
	}
	for i, want := range []clientv1.PromotionConditionKind{
		clientv1.PromotionConditionKind_PROMOTION_CONDITION_KIND_LEVEL, clientv1.PromotionConditionKind_PROMOTION_CONDITION_KIND_STAT,
		clientv1.PromotionConditionKind_PROMOTION_CONDITION_KIND_SKILL, clientv1.PromotionConditionKind_PROMOTION_CONDITION_KIND_QUEST,
	} {
		if got := d.Promotion.Conditions[i]; got.Kind != want {
			t.Errorf("condition %d is %v, want %v", i, got.Kind, want)
		}
	}
}

// A PiecesAdded tells of each piece with what gave it, by the item module's name for the cause; an unknown cause names none.
func TestPiecesAddedNamesEachPieceAndItsCause(t *testing.T) {
	for cause, want := range map[world.PieceCause]string{world.PieceFromQuest: "quest", world.PieceFromFeat: "feat", world.PieceCause(9): ""} {
		got := piecesAdded(world.PiecesAdded{Pieces: []string{"bronze_sword", "bronze_knife"}, Cause: cause})
		if len(got.Pieces) != 2 || got.Pieces[0].Id != "bronze_sword" || got.Pieces[1].Id != "bronze_knife" ||
			got.Pieces[0].Cause != want ||
			got.Pieces[1].Cause != want {
			t.Errorf("cause %d: %+v", cause, got)
		}
	}
}

// The causes a world event names a piece by are the item module's names for them: the handler may not import the item module, so the test holds them to it.
func TestThePieceCausesAreTheItemModulesNames(t *testing.T) {
	if pieceCauses[world.PieceFromQuest] != item.PieceFromQuest ||
		pieceCauses[world.PieceFromFeat] != item.PieceFromFeat {
		t.Fatalf("the causes are %v, the item module's %q and %q", pieceCauses, item.PieceFromQuest, item.PieceFromFeat)
	}
}

// A forge try's result reaches the client as its enum, each of the three, and an unknown one as unspecified.
func TestEnhancedResultsReachTheClientByName(t *testing.T) {
	for result, want := range map[string]clientv1.EnhanceResult{
		"succeeded": clientv1.EnhanceResult_ENHANCE_RESULT_SUCCEEDED,
		"failed":    clientv1.EnhanceResult_ENHANCE_RESULT_FAILED,
		"broken":    clientv1.EnhanceResult_ENHANCE_RESULT_BROKEN,
		"":          clientv1.EnhanceResult_ENHANCE_RESULT_UNSPECIFIED,
	} {
		if got := enhanced(world.Enhanced{Result: result}).GetResult(); got != want {
			t.Errorf("%q reaches the client as %v; want %v", result, got, want)
		}
	}
}

func TestTradeRefusalsReachTheClientByName(t *testing.T) {
	who := kernel.NewCharacterID()
	for why, want := range map[world.TradeRefusalReason]clientv1.TradeRefusalReason{
		world.RefusedEquipTabFull: clientv1.TradeRefusalReason_TRADE_REFUSAL_REASON_EQUIP_TAB_FULL, world.RefusedUseTabFull: clientv1.TradeRefusalReason_TRADE_REFUSAL_REASON_USE_TAB_FULL,
		world.RefusedEtcTabFull: clientv1.TradeRefusalReason_TRADE_REFUSAL_REASON_ETC_TAB_FULL, world.RefusedNotEnoughGold: clientv1.TradeRefusalReason_TRADE_REFUSAL_REASON_NOT_ENOUGH_GOLD,
	} {
		got := tradeState(world.TradeState{Refused: &world.TradeRefusal{Character: who, Reason: why}}).GetRefused()
		if got.GetReason() != want || got.GetCharacterId() != who.String() {
			t.Errorf(
				"%s reached the client as %v for %v; want %v for %v",
				why,
				got.GetReason(),
				got.GetCharacterId(),
				want,
				who,
			)
		}
	}
	if tradeState(world.TradeState{}).GetRefused() != nil {
		t.Error("a state with no refusal carries one")
	}
}

func TestTradeEndsReachTheClientByName(t *testing.T) {
	for why, want := range map[world.TradeEnd]clientv1.TradeEnd{
		"done": clientv1.TradeEnd_TRADE_END_DONE, "cancelled": clientv1.TradeEnd_TRADE_END_CANCELLED, "expired": clientv1.TradeEnd_TRADE_END_EXPIRED,
		"combat": clientv1.TradeEnd_TRADE_END_COMBAT, "died": clientv1.TradeEnd_TRADE_END_DIED, "left": clientv1.TradeEnd_TRADE_END_LEFT, "apart": clientv1.TradeEnd_TRADE_END_APART,
	} {
		if got := tradeEnded(world.TradeEnded{Reason: why}).GetReason(); got != want {
			t.Errorf("%s reached the client as %v; want %v", why, got, want)
		}
	}
}

// Each loot kind and offer state reaches the client as its own; one the wire doesn't know reads as unspecified.
func TestEachMovedEnumKeepsItsName(t *testing.T) {
	for kind, want := range map[world.LootKind]clientv1.LootKind{world.LootTaken: clientv1.LootKind_LOOT_KIND_TAKEN, world.LootLeft: clientv1.LootKind_LOOT_KIND_LEFT, world.LootKind(9): 0} {
		if got := loot(world.Loot{Kind: kind}).Kind; got != want {
			t.Errorf("loot kind %d: %v, want %v", kind, got, want)
		}
	}
	for state, want := range map[world.OfferState]clientv1.QuestOfferState{
		world.OfferAvailable: clientv1.QuestOfferState_QUEST_OFFER_STATE_AVAILABLE, world.OfferActive: clientv1.QuestOfferState_QUEST_OFFER_STATE_ACTIVE,
		world.OfferFinished: clientv1.QuestOfferState_QUEST_OFFER_STATE_FINISHED, world.OfferUnmet: clientv1.QuestOfferState_QUEST_OFFER_STATE_CONDITIONS_UNMET, world.OfferState(9): 0,
	} {
		d := npcDialog(world.NpcDialog{Gives: []world.QuestOffer{{Quest: "q", State: state}}})
		if len(d.Gives) != 1 || d.Gives[0].State != want {
			t.Errorf("offer state %d: %+v, want %v", state, d.Gives, want)
		}
	}
}

// Each item, loot, quest and trade event is the client's message, with the values the wire names by their own.
func TestEachEconomyEventIsTheMessageTheClientReads(t *testing.T) {
	p2 := kernel.NewCharacterID()
	itemID1, _ := kernel.ParseItemID("00000000-0000-7000-8000-0000000000a1")
	itemID2, _ := kernel.ParseItemID("00000000-0000-7000-8000-0000000000a2")
	bowRoll := &progression.ItemStats{
		STR: 1, DEX: 2, INT: 3, AGI: 4, VIT: 5, PhysicalAttack: 6, MagicAttack: 7, PhysicalDefense: 8, MagicDefense: 9,
		MaxHP: 10, Accuracy: 11, Evasion: 12, CritRate: 13, CritDamage: 14, Penetration: 15, HPRegen: 16,
		CooldownSpeed: 17, MoveSpeed: 18,
	}
	wireBowRoll := &clientv1.ItemView{
		ItemId:   itemID2.String(),
		Template: "short_bow",
		Quantity: 1,
		Stats: &clientv1.ItemStats{
			Str:             1,
			Dex:             2,
			Int:             3,
			Agi:             4,
			Vit:             5,
			PhysicalAttack:  6,
			MagicAttack:     7,
			PhysicalDefense: 8,
			MagicDefense:    9,
			MaxHp:           10,
			Accuracy:        11,
			Evasion:         12,
			CritRate:        13,
			CritDamage:      14,
			Penetration:     15,
			HpRegen:         16,
			CooldownSpeed:   17,
			MoveSpeed:       18,
		},
	}
	for _, c := range []struct {
		got  any
		want proto.Message
	}{
		{
			msg(world.PiecesAdded{Pieces: []string{"bronze_sword", "bronze_knife"}, Cause: world.PieceFromQuest}),
			&clientv1.PiecesAdded{
				Pieces: []*clientv1.AddedPiece{
					{Id: "bronze_sword", Cause: "quest"},
					{Id: "bronze_knife", Cause: "quest"},
				},
			},
		},
		{
			msg(world.InventoryChanged{
				Revision: 5,
				Slots: []world.Slot{
					{Tab: "etc", Slot: 1},
					{Tab: "etc", Slot: 2, Item: &world.SlotItem{ID: itemID1, Template: "slime_gel", Quantity: 3}},
				},
			}),
			&clientv1.InventoryChanged{
				Revision: 5,
				Slots: []*clientv1.InventorySlot{
					{Tab: "etc", Slot: 1},
					{
						Tab:  "etc",
						Slot: 2,
						Item: &clientv1.ItemView{
							ItemId:   itemID1.String(),
							Template: "slime_gel",
							Tab:      "etc",
							Slot:     2,
							Quantity: 3,
						},
					},
				},
			},
		},
		{
			msg(world.InventoryChanged{
				Revision: 6,
				Slots:    []world.Slot{{Tab: "equip", Slot: 0}},
				Equipment: []world.EquipSlot{
					{
						Slot: "weapon",
						Item: &world.SlotItem{ID: itemID2, Template: "short_bow", Quantity: 1, Stats: bowRoll},
					},
					{Slot: "hat"},
				},
			}),
			&clientv1.InventoryChanged{
				Revision:  6,
				Slots:     []*clientv1.InventorySlot{{Tab: "equip", Slot: 0}},
				Equipment: []*clientv1.EquipSlot{{EquipSlot: "weapon", Item: wireBowRoll}, {EquipSlot: "hat"}},
			},
		},
		{
			msg(world.Loot{
				Kind:      world.LootTaken,
				MapID:     "forest",
				Pouch:     7,
				Owner:     p2,
				OwnerName: "Robin",
				Items: []world.LootItem{
					{Template: "slime_gel", Quantity: 2},
					{Template: "red_potion", Quantity: 1},
				},
			}),
			&clientv1.Loot{
				Kind:      clientv1.LootKind_LOOT_KIND_TAKEN,
				MapId:     "forest",
				PouchId:   7,
				OwnerId:   p2.String(),
				OwnerName: "Robin",
				Items: []*clientv1.LootItem{
					{Template: "slime_gel", Quantity: 2},
					{Template: "red_potion", Quantity: 1},
				},
			},
		},
		{
			msg(world.Loot{Kind: world.LootLeft, Pouch: 9, Owner: p2}),
			&clientv1.Loot{
				Kind:    clientv1.LootKind_LOOT_KIND_LEFT,
				PouchId: 9,
				OwnerId: p2.String(),
				Items:   []*clientv1.LootItem{},
			},
		},
		{
			msg(world.NpcDialog{NPC: "town_guide", Gives: []world.QuestOffer{
				{
					Quest: "a",
					State: world.OfferAvailable,
				},
				{Quest: "b", State: world.OfferActive},
				{Quest: "c", State: world.OfferFinished},
				{
					Quest: "d",
					State: world.OfferUnmet,
					Unmet: world.Unmet{Level: 5, Class: "thief", Quests: []string{"a"}},
				},
			}, Takes: []world.QuestTurnIn{{Quest: "b", Ready: true}, {Quest: "e"}}}),
			&clientv1.NpcDialog{NpcId: "town_guide", Gives: []*clientv1.QuestOffer{
				{
					QuestId: "a",
					State:   clientv1.QuestOfferState_QUEST_OFFER_STATE_AVAILABLE,
				},
				{QuestId: "b", State: clientv1.QuestOfferState_QUEST_OFFER_STATE_ACTIVE},
				{QuestId: "c", State: clientv1.QuestOfferState_QUEST_OFFER_STATE_FINISHED},
				{
					QuestId: "d",
					State:   clientv1.QuestOfferState_QUEST_OFFER_STATE_CONDITIONS_UNMET,
					Unmet:   &clientv1.QuestConditions{Level: 5, Class: "thief", Quests: []string{"a"}},
				},
			}, Takes: []*clientv1.QuestTurnIn{{QuestId: "b", Ready: true}, {QuestId: "e"}}},
		},
		{
			msg(world.NpcDialog{
				NPC: "warrior_trainer",
				Promotion: &world.PromotionOffer{Class: "warrior", Conditions: []world.Condition{
					{
						Kind: world.ConditionLevel,
						Need: 10,
						Have: 9,
					},
					{Kind: world.ConditionStat, ID: "str", Need: 30, Have: 30},
					{
						Kind: world.ConditionSkill,
						ID:   "strike",
						Need: 10,
						Have: 4,
					},
					{Kind: world.ConditionQuest, ID: "warriors_trial", Need: 1},
				}},
			}),
			&clientv1.NpcDialog{
				NpcId: "warrior_trainer",
				Promotion: &clientv1.PromotionOffer{Class: "warrior", Conditions: []*clientv1.PromotionCondition{
					{Kind: clientv1.PromotionConditionKind_PROMOTION_CONDITION_KIND_LEVEL, Need: 10, Have: 9},
					{
						Kind: clientv1.PromotionConditionKind_PROMOTION_CONDITION_KIND_STAT,
						Id:   "str",
						Need: 30,
						Have: 30,
					},
					{
						Kind: clientv1.PromotionConditionKind_PROMOTION_CONDITION_KIND_SKILL,
						Id:   "strike",
						Need: 10,
						Have: 4,
					},
					{
						Kind: clientv1.PromotionConditionKind_PROMOTION_CONDITION_KIND_QUEST,
						Id:   "warriors_trial",
						Need: 1,
					},
				}},
			},
		},
	} {
		if m, ok := c.got.(proto.Message); !ok || !proto.Equal(m, c.want) {
			t.Errorf("sent %v, want %v", c.got, c.want)
		}
	}
}

// sheetMatch is how a world sheet reaches the client: the invested skill points renamed, the free reset turned to whether it is left.
func sheetMatch(m copytest.Match, from, to string) copytest.Match {
	m.Renames[from+".Skills.Points"] = to + ".Skills.Invested"
	m.Renames[from+".Buffs.Left"] = to + ".Buffs.LeftMs"
	m.Skip[from+".Points.FreeResetUsed"] = "the sheet says whether the reset is left: TestTheSheetSaysWhetherTheFreeResetIsLeft"
	m.Skip[from+".Points.PaidResets"] = "the count keys the next paid reset's charge, which the client never needs"
	m.Computed[to+".Points.FreeResetLeft"] = "FreeResetUsed negated: TestTheSheetSaysWhetherTheFreeResetIsLeft"
	return m
}

// An HP-only change leaves the sheet unset, so the client keeps its stats; a changed sheet comes through.
func TestAStatsChangedKeepsAnUnsetSheetUnset(t *testing.T) {
	if sc := statsChanged(world.StatsChanged{HP: 50, MaxHP: 135}); sc.Sheet != nil || sc.Hp != 50 || sc.MaxHp != 135 {
		t.Fatalf("got %+v, want HP with no sheet", sc)
	}
	sh := world.Sheet{Points: world.Points{Unspent: 4}}
	sh.Primary.STR = 11
	if sc := statsChanged(
		world.StatsChanged{Sheet: &sh, HP: 50, MaxHP: 208},
	); sc.Sheet == nil || sc.Sheet.Primary.Str != 11 ||
		sc.Sheet.Points.Unspent != 4 {
		t.Fatalf("got %+v, want the sheet carried", sc)
	}
}

// The sheet says whether the free reset is left, not whether it is used.
func TestTheSheetSaysWhetherTheFreeResetIsLeft(t *testing.T) {
	for _, used := range []bool{false, true} {
		if got := sheet(world.Sheet{Points: world.Points{FreeResetUsed: used}}).Points.FreeResetLeft; got == used {
			t.Errorf("the reset used = %v went out as left = %v", used, got)
		}
	}
}

// A retime carries each running cooldown and buff with its time left as it goes out, and an empty one says none run.
func TestARetimeCarriesEachTimersTimeLeft(t *testing.T) {
	soon := time.Now().Add(time.Hour)
	sc := statsChanged(world.StatsChanged{HP: 5, MaxHP: 9, Timers: &world.SkillTimers{
		Cooldowns: map[string]time.Time{"strike": soon, "gone": time.Now().Add(-time.Second)},
		Buffs:     map[string]world.BuffTimer{"war_cry": {Until: soon, Points: 3, Trait: "rally"}},
	}})
	ts := sc.GetTimers().GetTimers()
	if len(ts) != 2 || ts[0].Skill != "strike" || ts[0].Kind != clientv1.SkillTimerKind_SKILL_TIMER_KIND_COOLDOWN ||
		ts[1].Skill != "war_cry" ||
		ts[1].Kind != clientv1.SkillTimerKind_SKILL_TIMER_KIND_BUFF ||
		ts[1].Points != 3 ||
		ts[1].Trait != "rally" {
		t.Fatalf("pushed %+v", sc)
	}
	for _, tm := range ts {
		if left := time.Duration(tm.LeftMs) * time.Millisecond; left <= 59*time.Minute || left > time.Hour {
			t.Errorf("%s has %v left, want about an hour", tm.Skill, left)
		}
	}
	if none := statsChanged(
		world.StatsChanged{Timers: &world.SkillTimers{}},
	); none.Timers == nil ||
		len(none.Timers.Timers) != 0 {
		t.Fatalf("an empty retime pushed %+v", none)
	}
	if plain := statsChanged(world.StatsChanged{HP: 5}); plain.Timers != nil {
		t.Fatal("a change of HP alone replaced the timers")
	}
}

// Each quest change and status reaches the client as its own; one the wire doesn't know reads as unspecified.
func TestEachQuestEnumKeepsItsName(t *testing.T) {
	for change, want := range map[world.QuestChange]clientv1.QuestChange{
		world.QuestProgressed: clientv1.QuestChange_QUEST_CHANGE_PROGRESSED, world.QuestAccepted: clientv1.QuestChange_QUEST_CHANGE_ACCEPTED,
		world.QuestHandedIn: clientv1.QuestChange_QUEST_CHANGE_HANDED_IN, world.QuestAbandoned: clientv1.QuestChange_QUEST_CHANGE_ABANDONED, world.QuestChange(9): 0,
	} {
		if got := questChanged(world.QuestChanged{Change: change}).Change; got != want {
			t.Errorf("quest change %d: %v, want %v", change, got, want)
		}
	}
	for status, want := range map[world.QuestStatus]clientv1.QuestStatus{
		world.QuestActive: clientv1.QuestStatus_QUEST_STATUS_ACTIVE, world.QuestFinished: clientv1.QuestStatus_QUEST_STATUS_FINISHED, world.QuestStatus(9): 0,
	} {
		if got := questChanged(world.QuestChanged{Quest: world.Quest{Status: status}}).Quest.Status; got != want {
			t.Errorf("quest status %d: %v, want %v", status, got, want)
		}
	}
}

// A battle counts its score and its capture points, and every other match its rounds' wins.
func TestAMatchStateNamesAScoreOrWinsByItsKind(t *testing.T) {
	st := world.MatchState{
		Wins:   [2]int{2, 1},
		Score:  [2]int{30, 28},
		Points: []world.CapturePoint{{ID: "a", Holder: 1, Progress: 0.5, Contested: true}},
	}
	rounds := matchState(st)
	if !slices.Equal(rounds.Wins, []int32{2, 1}) || rounds.Score != nil || rounds.Points != nil {
		t.Fatalf("a round match went out as %+v", rounds)
	}
	st.Battle = true
	battle := matchState(st)
	if !slices.Equal(battle.Score, []int32{30, 28}) || battle.Wins != nil || len(battle.Points) != 1 ||
		battle.Points[0].Id != "a" ||
		battle.Points[0].Holder != 1 ||
		battle.Points[0].Progress != 0.5 ||
		!battle.Points[0].Contested {
		t.Fatalf("a battle went out as %+v", battle)
	}
}

// A world's chat line is a map line.
func TestAWorldChatLineIsAMapLine(t *testing.T) {
	if got := chat(world.Chat{Text: "hi"}); got.Channel != clientv1.ChatChannel_CHAT_CHANNEL_MAP {
		t.Fatalf("became %+v", got)
	}
}

// Each cause of a teleport's cancel comes through as the wire's own; one it doesn't know is unspecified.
func TestATeleportCancelCarriesItsReason(t *testing.T) {
	for reason, want := range map[world.TeleportCancel]clientv1.TeleportCancelReason{
		world.TeleportMoved:     clientv1.TeleportCancelReason_TELEPORT_CANCEL_REASON_MOVED,
		world.TeleportActed:     clientv1.TeleportCancelReason_TELEPORT_CANCEL_REASON_ACTED,
		world.TeleportHit:       clientv1.TeleportCancelReason_TELEPORT_CANCEL_REASON_HIT,
		world.TeleportDied:      clientv1.TeleportCancelReason_TELEPORT_CANCEL_REASON_DIED,
		world.TeleportCancel(9): clientv1.TeleportCancelReason_TELEPORT_CANCEL_REASON_UNSPECIFIED,
	} {
		if got := teleportCancelled(world.TeleportCancelled{Reason: reason}); got.Reason != want {
			t.Errorf("reason %d: got %v, want %v", reason, got.Reason, want)
		}
	}
}

// Each teleport cancel and match phase reaches the client as its own; one the wire doesn't know reads as unspecified.
func TestEachRemainingEnumKeepsItsName(t *testing.T) {
	for phase, want := range map[world.MatchPhase]clientv1.MatchPhase{
		world.PhasePrep: clientv1.MatchPhase_MATCH_PHASE_PREP, world.PhaseCountdown: clientv1.MatchPhase_MATCH_PHASE_COUNTDOWN, world.PhaseFight: clientv1.MatchPhase_MATCH_PHASE_FIGHT,
		world.PhaseBetween: clientv1.MatchPhase_MATCH_PHASE_BETWEEN, world.PhaseResult: clientv1.MatchPhase_MATCH_PHASE_RESULT,
	} {
		if got := matchState(world.MatchState{Phase: phase}).Phase; got != want {
			t.Errorf("match phase %d: %v, want %v", phase, got, want)
		}
	}
}

// ownStateFields are the fields of a view's state that only the player's own reconcile reads, which go in OwnState.
var ownStateFields = []string{"Move", "Held", "Slow", "Walk", "Beats", "Ceiling", "Jumped", "Pressed"}

const ownStateReason = "the player's own state, in OwnState alone: TestAnOwnStateKeepsItsValues"

// ownStateOf skips the fields of the views at from that only OwnState carries.
func ownStateOf(m copytest.Match, from string) copytest.Match {
	for _, f := range ownStateFields {
		m.Skip[from+"State."+f] = ownStateReason
	}
	return m
}

// ownStateTo renames the state fields of the view at from into the OwnState at to.
func ownStateTo(m copytest.Match, from, to string) copytest.Match {
	for _, f := range ownStateFields {
		m.Renames[from+"State."+f] = to + f
	}
	m.Renames[from+"State.Move.VX"], m.Renames[from+"State.Move.VZ"] = to+"Move.Vx", to+"Move.Vz"
	return m
}

// A frame's part reaches every player sent it with every value the world sent, the removed players by their IDs.
func TestAFramesPartKeepsItsValues(t *testing.T) {
	m := match()
	with(m.Renames, map[string]string{"Removed": "RemovedPlayers", "Boss.ID": "Boss.Id", "Mobs.ID": "Mobs.Id"})
	m.Renames["Players.Look.Revision"] = ""
	m.Renames["Players.WeaponEnhancement"] = "Players.Look.WeaponEnhancement"
	m.Skip["Players.Look.Revision"] = "the revision stays on the server"
	m.Computed["AckSeq"] = "a part is no player's: TestAFramesRecipientKeepsItsValues"
	ownStateOf(m, "Players.")
	m.Computed["OwnState"] = "a part is no player's: TestAFramesRecipientKeepsItsValues"
	if got := named[world.Part, clientv1.Delta](m).Diff(partDelta); len(got) > 0 {
		t.Error(got)
	}
}

// A frame's share for one player alone carries their input acknowledged, their energy, what they stopped seeing, their own view and pouches.
func TestAFramesRecipientKeepsItsValues(t *testing.T) {
	const shared = "the frame's parts they're sent are the shared ones: TestAFramesPartKeepsItsValues"
	const elsewhere = "the delivery names who gets it, not the message"
	m := match()
	with(
		m.Skip,
		map[string]string{
			"Character":       elsewhere,
			"Connection":      elsewhere,
			"Parts":           shared,
			"Own":             "a player's own view: TestAPlayersOwnViewKeepsItsValues",
			"OwnInParts":      "whether the own view is left out of their share: TestAFrameLeavesOutAnOwnViewASharedPartCarries",
			"Pouches.Changed": "a pouch: the Snapshot row of TestEveryWorldEventKeepsItsValues",
		},
	)
	with(
		m.Renames,
		map[string]string{
			"Pouches.Gone":   "PouchesGone",
			"Unseen.Players": "Unseen.Players",
			"Unseen.Mobs":    "Unseen.Mobs",
		},
	)
	ownStateTo(m, "Own.", "OwnState.")
	got := named[world.Recipient, clientv1.Delta](m).Diff(func(r world.Recipient) *clientv1.Delta {
		d := recipientDelta(r)
		d.Players, d.Pouches = nil, nil
		return d
	})
	if len(got) > 0 {
		t.Error(got)
	}
}

// A player's own view reaches them whole with every value the world sent, and as nothing when it didn't change.
func TestAPlayersOwnViewKeepsItsValues(t *testing.T) {
	m := match()
	m.Skip["Look.Revision"] = "the revision stays on the server"
	m.Renames["WeaponEnhancement"] = "Look.WeaponEnhancement"
	ownStateOf(m, "")
	if got := named[world.PlayerView, clientv1.PlayerView](m).Diff(
		func(v world.PlayerView) *clientv1.PlayerView { return ownView(&v)[0] },
	); len(
		got,
	) > 0 {
		t.Error(got)
	}
	if ownView(nil) != nil {
		t.Error("an unchanged view went out")
	}
}

// A player's own state reaches them with every value the world sent.
func TestAnOwnStateKeepsItsValues(t *testing.T) {
	m := match()
	for _, f := range []string{
		"ID", "Slot", "Name", "Class", "Level", "HP", "MaxHP", "Dead", "Invulnerable", "Dodging", "Shield", "Aim",
		"Statuses", "Team", "Bot", "Look", "WeaponEnhancement", "State.X", "State.Y", "State.Z", "State.VX", "State.VY",
		"State.VZ", "State.HX", "State.HZ", "State.OnGround", "State.Sprint", "State.Flying", "State.Plunging", "State.Climb",
	} {
		m.Skip[f] = "a field of the view: TestAPlayersOwnViewKeepsItsValues"
	}
	for _, f := range ownStateFields {
		m.Renames["State."+f] = f
	}
	m.Renames["State.Move.VX"], m.Renames["State.Move.VZ"] = "Move.Vx", "Move.Vz"
	if got := named[world.PlayerView, clientv1.OwnState](m).Diff(ownState); len(got) > 0 {
		t.Error(got)
	}
}

// A mob's pose comes through, so a player who joins sees a downed mob; a pose the wire doesn't know is standing.
func TestAMobCarriesItsPose(t *testing.T) {
	for pose, want := range map[world.MobPose]clientv1.MobPose{
		world.Standing:   clientv1.MobPose_MOB_POSE_UNSPECIFIED,
		world.Flinching:  clientv1.MobPose_MOB_POSE_FLINCH,
		world.Down:       clientv1.MobPose_MOB_POSE_DOWN,
		world.Rising:     clientv1.MobPose_MOB_POSE_RISING,
		world.MobPose(9): clientv1.MobPose_MOB_POSE_UNSPECIFIED,
	} {
		if s := snapshot(
			world.Snapshot{Mobs: []world.MobView{{ID: 4, Pose: pose}}},
		); len(s.Mobs) != 1 ||
			s.Mobs[0].Pose != want {
			t.Errorf("pose %d: got %+v, want a mob in pose %v", pose, s.Mobs, want)
		}
	}
}

// A Snapshot carries the map's field boss while one is up, the beaten one with its time back while it's down, and neither on a map without one.
func TestASnapshotCarriesTheFieldBossUpOrDown(t *testing.T) {
	up := snapshot(world.Snapshot{FieldBoss: &world.FieldBoss{Mob: 9, Type: "king_slime"}})
	if up.FieldBoss == nil || up.FieldBoss.MobId != 9 || up.FieldBoss.Type != "king_slime" || up.FieldBossGone != nil {
		t.Fatalf("got %+v, want the king up", up)
	}
	down := snapshot(
		world.Snapshot{FieldBossGone: &world.FieldBossGone{Mob: 9, Type: "king_slime", BackIn: 3 * time.Minute}},
	)
	if down.FieldBoss != nil || down.FieldBossGone == nil || down.FieldBossGone.MobId != 9 ||
		down.FieldBossGone.BackInMs != 180000 {
		t.Fatalf("got %+v, want the king back in 3 minutes", down)
	}
	none := snapshot(world.Snapshot{MapID: "town"})
	if none.FieldBoss != nil || none.FieldBossGone != nil {
		t.Fatalf("got %+v, want no boss", none)
	}
}

// Each loot kind, pouch kind, quest change, quest status and offer state reaches the client as its own; one the wire doesn't know reads as unspecified.
func TestEachViewEnumKeepsItsName(t *testing.T) {
	for kind, want := range map[world.PouchKind]clientv1.PouchKind{world.PouchSmall: clientv1.PouchKind_POUCH_KIND_POUCH, world.PouchBox: clientv1.PouchKind_POUCH_KIND_BOX, world.PouchKind(9): 0} {
		if got := snapshot(world.Snapshot{Pouches: []world.PouchView{{Kind: kind}}}).Pouches[0].Kind; got != want {
			t.Errorf("pouch kind %d: %v, want %v", kind, got, want)
		}
	}
}

// A part that carries the player's own view whole leaves it out of their share, whose OwnState stays.
func TestAFrameLeavesOutAnOwnViewASharedPartCarries(t *testing.T) {
	own := &world.PlayerView{State: sim.State{Held: 30}}
	inPart := recipientDelta(world.Recipient{Own: own, OwnInParts: true})
	if len(inPart.Players) != 0 || inPart.OwnState.GetHeld() != 30 {
		t.Errorf("a view in a part went out as %+v", inPart)
	}
	alone := recipientDelta(world.Recipient{Own: own})
	if len(alone.Players) != 1 || alone.OwnState.GetHeld() != 30 {
		t.Errorf("a view alone went out as %+v", alone)
	}
}

// A detach is no message, and a frame is one only for the recipient it is cut for: neither goes through as itself.
func TestAFrameAndADetachHaveNoMessageOfTheirOwn(t *testing.T) {
	for _, event := range []any{world.Frame{}, &world.Frame{}, world.Detached{}} {
		if m, err := worldMessage(NewCache(), event); err == nil {
			t.Errorf("%T made %T", event, m)
		}
	}
}

// worldEvents are the events a map raises, a zero value of each; a new one has no message until it is added here and to worldMessage, and the copy-row rule holds each to its row in this file.
var worldEvents = []any{
	world.Snapshot{}, world.Damage{}, world.AreaEntered{}, world.AttackUsed{}, world.SkillUsed{}, world.MobAttacked{},
	world.Died{}, world.Respawned{}, world.ExpGained{}, world.LevelUp{}, world.StatsChanged{}, world.Promoted{},
	world.QuestChanged{}, world.Chat{}, world.Explored{}, world.WaypointFound{}, world.TeleportCancelled{},
	world.Teleport{}, world.FieldBoss{}, world.FieldBossGone{}, world.MatchState{}, world.ArenaBar{},
	world.PartySpots{}, world.InventoryChanged{}, world.WalletChanged{}, world.Enhanced{}, world.MarketSold{},
	world.Loot{}, world.PiecesAdded{}, world.NpcDialog{}, world.TradeInvited{}, world.TradeState{},
	world.TradeEnded{},
}

// Every event a map raises has a message a connection can send: the client's own, which an event the outbox could not send would never be.
func TestEveryWorldEventHasAMessage(t *testing.T) {
	for _, event := range worldEvents {
		got, err := worldMessage(NewCache(), event)
		if _, ok := got.(proto.Message); err != nil || !ok {
			t.Errorf("%T made %T, error %v", event, got, err)
		}
	}
	frame := &world.Frame{Parts: []world.Part{{}}}
	got, err := worldMessage(NewCache(), world.Framed{Frame: frame, To: world.Recipient{Parts: []int{0}}})
	if _, ok := got.(wsconn.Spliced); err != nil || !ok {
		t.Errorf("a frame for a recipient made %T, error %v", got, err)
	}
}

// A map's event is delivered as a world delivery: held through a join, and its tick shifted past the last one sent after a restart of the world's ticks.
func TestAMapsEventsAreDeliveredAsWorldDeliveries(t *testing.T) {
	o, s := outboxOver()
	frames := NewCache()
	tell := func(tick uint64, starts bool) {
		t.Helper()
		d := model.Delivery{Tick: tick, Starts: starts, Event: world.ExpGained{Amount: 1}}
		World(o, frames, d)
	}
	o.Hold()
	tell(5, true)
	o.Release("town", &clientv1.Welcome{}, nil)
	tell(6, false)
	o.Hold() // the world restarted: its ticks start from 1
	tell(1, true)
	o.Release("town", &clientv1.Welcome{}, nil)
	var ticks []uint64
	s.mu.Lock()
	for _, m := range s.sent {
		if m.Type == "ExpGained" {
			ticks = append(ticks, m.Tick)
		}
	}
	s.mu.Unlock()
	if want := []uint64{5, 6, 7}; !slices.Equal(ticks, want) {
		t.Fatalf("ticks %v, want %v", ticks, want)
	}
}

// plain keeps what the outbox sent as it is, as a connection's queue does before its writer reaches it.
type plain struct {
	socket
	counted []string
}

func (p *plain) MessageOut(msgType string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.counted = append(p.counted, msgType)
}

func (p *plain) Send(m wsconn.Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sent = append(p.sent, m)
	return nil
}

// A world delivery is made on the connection's writer, not by the map's tick: pushing it makes and counts nothing, and the writer's resolve makes the message, once.
func TestAWorldDeliveryIsMadeWhenTheWriterReachesIt(t *testing.T) {
	p := &plain{}
	o := NewOutbox(p, p, slog.New(slog.DiscardHandler))
	World(o, NewCache(), model.Delivery{Tick: 4, Event: world.ExpGained{Amount: 1}})
	if len(p.sent) != 1 || len(p.counted) != 0 {
		t.Fatalf("sent %d, counted %v; want one queued message, none made yet", len(p.sent), p.counted)
	}
	later, ok := p.sent[0].Data.(wsconn.Deferred)
	if !ok || p.sent[0].Tick != 4 {
		t.Fatalf("queued %+v, want a deferred message at tick 4", p.sent[0])
	}
	data, ok := later.Resolve()
	if _, isProto := data.(proto.Message); !ok || !isProto || len(p.counted) != 1 || p.counted[0] != "ExpGained" {
		t.Fatalf("resolved %T (%v), counted %v; want the ExpGained, counted once", data, ok, p.counted)
	}
}

// An event no map raises is logged and skipped by the writer; the next message is untouched.
func TestAnEventThatIsNoMessageIsSkippedByTheWriter(t *testing.T) {
	p := &plain{}
	o := NewOutbox(p, p, slog.New(slog.DiscardHandler))
	World(o, NewCache(), model.Delivery{Tick: 4, Event: struct{ unknown int }{}})
	later := p.sent[0].Data.(wsconn.Deferred)
	if data, ok := later.Resolve(); ok || data != nil || len(p.counted) != 0 {
		t.Fatalf("resolved %v, %v, counted %v; want it skipped", data, ok, p.counted)
	}
}

package world

import (
	"go/token"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/world"
	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
	"finga/internal/model/sim"
	"finga/pkg/copytest"

	"google.golang.org/protobuf/proto"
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

// with adds renames, skips or computed paths to a map of a Match.
func with(m map[string]string, add map[string]string) map[string]string {
	maps.Copy(m, add)
	return m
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

// Each world event reaches the client as its message, with every value the world sent where the wire's own name for it says, but those the wire leaves out.
func TestEveryWorldEventKeepsItsValues(t *testing.T) {
	levelUpRows := func(from string) copytest.Match {
		m := sheetMatch(match(), "Sheet", "Sheet")
		m.Computed["Energy"] = "a level-up's energy comes with the frames"
		return m
	}
	for name, diff := range map[string]func() []string{
		"Snapshot": func() []string {
			m := match()
			with(m.Skip, map[string]string{"MapID": "the join or the teleport names the map", "Players.Look.Revision": "the revision stays on the server"})
			with(m.Renames, map[string]string{"Players.WeaponEnhancement": "Players.Look.WeaponEnhancement", "FieldBoss.Mob": "FieldBoss.MobId", "FieldBossGone.Mob": "FieldBossGone.MobId", "FieldBossGone.BackIn": "FieldBossGone.BackInMs", "Pouches.GoneIn": "Pouches.GoneInMs", "Pouches.Items.ID": "Pouches.Items.Item"})
			m.Skip["Own"] = "the joiner's own view is in Players whole: the state only it reads is in OwnState"
			ownStateTo(m, "Own.", "OwnState.")
			ownStateOf(m, "Players.")
			return named[world.Snapshot, clientv1.Snapshot](m).Diff(snapshot)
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
		"MatchState": func() []string {
			m := match()
			with(m.Renames, map[string]string{"EndsIn": "EndsInMs", "Sides.ID": "Sides.Fighters.Id", "Sides.Name": "Sides.Fighters.Name", "Sides.Class": "Sides.Fighters.Class", "Sides.Bot": "Sides.Fighters.Bot", "Sides.Away": "Sides.Fighters.Away"})
			const battle = "a battle's or a round match's own: TestAMatchStateNamesAScoreOrWinsByItsKind"
			with(m.Skip, map[string]string{"Battle": battle, "Score": battle, "Points": battle, "Wins": battle})
			with(m.Computed, map[string]string{"Score": battle, "Points.Id": battle, "Points.Holder": battle, "Points.Progress": battle, "Points.Contested": battle, "Wins": battle})
			return named[world.MatchState, clientv1.MatchState](m).Diff(matchState)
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
		"Chat": func() []string {
			m := match()
			m.Computed["Channel"] = "the world's lines are map lines: TestAWorldChatLineIsAMapLine"
			return named[world.Chat, clientv1.ChatMessage](m).Diff(chat)
		},
		"QuestChanged": func() []string {
			m := match()
			with(m.Renames, map[string]string{"ID": "Quest.QuestId", "Quest.Progress": "Quest.Progress", "Quest.TimesFinished": "Quest.TimesFinished"})
			m.Skip["Quest.Status"], m.Computed["Quest.Status"] = enumMapped, enumMapped
			return named[world.QuestChanged, clientv1.QuestChanged](m).Diff(questChanged)
		},
	} {
		if got := diff(); len(got) > 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
	_ = []any{kernel.CharacterID{}, time.Second, proto.Equal}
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

// A world's chat line is a map line.
func TestAWorldChatLineIsAMapLine(t *testing.T) {
	if got := chat(world.Chat{Text: "hi"}); got.Channel != clientv1.ChatChannel_CHAT_CHANNEL_MAP {
		t.Fatalf("became %+v", got)
	}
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
func TestEachWorldEnumKeepsItsName(t *testing.T) {
	for kind, want := range map[world.PouchKind]clientv1.PouchKind{world.PouchSmall: clientv1.PouchKind_POUCH_KIND_POUCH, world.PouchBox: clientv1.PouchKind_POUCH_KIND_BOX, world.PouchKind(9): 0} {
		if got := snapshot(world.Snapshot{Pouches: []world.PouchView{{Kind: kind}}}).Pouches[0].Kind; got != want {
			t.Errorf("pouch kind %d: %v, want %v", kind, got, want)
		}
	}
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
	for phase, want := range map[world.MatchPhase]clientv1.MatchPhase{
		world.PhasePrep: clientv1.MatchPhase_MATCH_PHASE_PREP, world.PhaseCountdown: clientv1.MatchPhase_MATCH_PHASE_COUNTDOWN, world.PhaseFight: clientv1.MatchPhase_MATCH_PHASE_FIGHT,
		world.PhaseBetween: clientv1.MatchPhase_MATCH_PHASE_BETWEEN, world.PhaseResult: clientv1.MatchPhase_MATCH_PHASE_RESULT,
	} {
		if got := matchState(world.MatchState{Phase: phase}).Phase; got != want {
			t.Errorf("match phase %d: %v, want %v", phase, got, want)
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

// A frame and a detach never reach an outbox as themselves: the adapter turns the first into one Framed per recipient and the second into a join again, so neither has an encoder, and the Framed has the one.
func TestAFrameAndADetachHaveNoEncoderOfTheirOwn(t *testing.T) {
	e := transport.NewEncoders()
	if err := Encoders(e); err != nil {
		t.Fatal(err)
	}
	if err := e.Encode(func(world.Frame) any { return nil }); err != nil {
		t.Errorf("a frame already has an encoder: %v", err)
	}
	if err := e.Encode(func(world.Detached) any { return nil }); err != nil {
		t.Errorf("a detach already has an encoder: %v", err)
	}
	if err := e.Encode(func(world.Framed) any { return nil }); err == nil {
		t.Error("a Framed has no encoder")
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

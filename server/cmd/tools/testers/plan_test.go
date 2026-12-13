package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/handler/adminapi"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/gamedata/gamedatatest"
	"finga/internal/shared/progression"
)

func testerNamed(t *testing.T, username string) tester {
	t.Helper()
	for _, tr := range testers {
		if tr.username == username {
			return tr
		}
	}
	t.Fatalf("no tester %s", username)
	return tester{}
}

func TestEachCappedTesterIsItsClassAtTheCapWithItsPromotionMetAndEveryPointPlaced(t *testing.T) {
	data := gamedatatest.Shipped(t)
	rules := data.StatRules()
	for _, name := range []string{"test_warrior", "test_thief", "test_bowman", "test_magician"} {
		t.Run(name, func(t *testing.T) {
			tr := testerNamed(t, name)
			sd, err := plan(data, tr)
			if err != nil {
				t.Fatal(err)
			}
			if sd.class.ID != tr.future || sd.level != data.LevelCap() {
				t.Fatalf(
					"a %s at level %d; want a %s at the cap, %d",
					sd.class.ID,
					sd.level,
					tr.future,
					data.LevelCap(),
				)
			}
			own := progression.AddStats(data.StartClass().BaseStats, sd.stats)
			need := sd.class.Promotion.Stats
			if own.STR < need.STR || own.DEX < need.DEX || own.INT < need.INT || own.AGI < need.AGI ||
				own.VIT < need.VIT {
				t.Errorf("own stats %+v short of the promotion's %+v", own, need)
			}
			if left := sd.unspent - sd.stats.Total(); left < 0 || left >= sd.class.AutoAssign.Total() {
				t.Errorf("%d of %d points left; want less than a whole split", left, sd.unspent)
			}
			total := int32(0)
			for _, n := range sd.skills {
				total += n
			}
			if int(total) != sd.unspentSkills || sd.unspentSkills != (sd.level-1)*rules.SkillPointsPerLevel {
				t.Errorf("skills %v place %d of %d", sd.skills, total, sd.unspentSkills)
			}
			for skill, n := range sd.class.Promotion.Skills {
				if int(sd.skills[skill]) < n {
					t.Errorf("%s has %d points; the promotion asks %d", skill, sd.skills[skill], n)
				}
			}
			if sd.skills[sd.class.Skills[0]] == 0 {
				t.Errorf(
					"nothing in %s, the class's first skill, after the promotion: %v",
					sd.class.Skills[0],
					sd.skills,
				)
			}
			if len(sd.quests) != 1 || sd.quests[0].Status != "finished" || sd.quests[0].TimesFinished != 1 {
				t.Errorf("quests %v; want its trial finished once", sd.quests)
			}
			// Before its points are spent, as the world caps them at the first join.
			d := progression.DeriveStats(
				rules,
				sd.class.ID,
				sd.level,
				data.StartClass().BaseStats,
				progression.ItemStats{},
			)
			if sd.hp != d.MaxHP || sd.energy != data.Energy().Max || sd.hp <= 0 {
				t.Errorf(
					"HP %d and energy %d; want full at the first join, %d and %d",
					sd.hp,
					sd.energy,
					d.MaxHP,
					data.Energy().Max,
				)
			}
		})
	}
}

func TestCappedGearIsTheBestEachSlotTakesAndAllOfItCanBeWorn(t *testing.T) {
	data := gamedatatest.Shipped(t)
	sd, err := plan(data, testerNamed(t, "test_warrior"))
	if err != nil {
		t.Fatal(err)
	}
	own := progression.AddStats(data.StartClass().BaseStats, sd.stats)
	slots := map[string]bool{}
	for _, p := range sd.gear {
		it, _ := data.Item(p.template)
		if slots[p.slot] {
			t.Errorf("two pieces for %s", p.slot)
		}
		slots[p.slot] = true
		if u := progression.Meets(it, sd.level, sd.class, own); u != progression.NothingUnmet {
			t.Errorf("%s in %s can't be worn: %v", p.template, p.slot, u)
		}
		if p.roll == nil || !p.roll.Fits(it.Rolls) {
			t.Errorf("%s rolled %+v, outside its ranges", p.template, p.roll)
		}
		slot, _ := data.EquipSlot(p.slot)
		for _, other := range data.Items() {
			if other.Slot == slot.Kind && other.MinLevel > it.MinLevel &&
				progression.Meets(other, sd.level, sd.class, own) == progression.NothingUnmet {
				t.Errorf("%s in %s, though %s is a later band it can wear", p.template, p.slot, other.ID)
			}
		}
	}
	if len(slots) != len(data.EquipSlots()) {
		t.Errorf("gear for %d of %d slots: %v", len(slots), len(data.EquipSlots()), sd.gear)
	}
	if weapon, _ := data.Item(sd.gear[0].template); weapon.Class != "warrior" {
		t.Errorf("a Warrior's weapon is %s, a %q one", weapon.ID, weapon.Class)
	}
	want := map[string]int{"white_potion": 100}
	for _, p := range sd.potions {
		if want[p.template] != p.quantity {
			t.Errorf("%d %s", p.quantity, p.template)
		}
		delete(want, p.template)
	}
	if len(want) > 0 {
		t.Errorf("no %v among %v", want, sd.potions)
	}
}

func TestThePromotableTesterMeetsEveryConditionButHandingInItsTrial(t *testing.T) {
	data := gamedatatest.Shipped(t)
	sd, err := plan(data, testerNamed(t, "test_promote"))
	if err != nil {
		t.Fatal(err)
	}
	warrior, _ := data.Class("warrior")
	if sd.class.ID != data.StartClass().ID || sd.level != warrior.Promotion.Level {
		t.Fatalf("a %s at level %d; want a Beginner at the Warrior's promotion level", sd.class.ID, sd.level)
	}
	own := progression.AddStats(data.StartClass().BaseStats, sd.stats)
	if own.STR < warrior.Promotion.Stats.STR || int(sd.skills["strike"]) < warrior.Promotion.Skills["strike"] {
		t.Errorf(
			"own %+v and skills %v; the Warrior's promotion asks STR %d and Strike %d",
			own,
			sd.skills,
			warrior.Promotion.Stats.STR,
			warrior.Promotion.Skills["strike"],
		)
	}
	trial, _ := data.Quest("warriors_trial")
	q := sd.quests[0]
	if len(sd.quests) != 1 || q.ID != trial.ID || q.Status != "active" || q.Progress[0] != trial.Objectives[0].Count {
		t.Errorf("quests %v; want the Warrior's Trial active and done", sd.quests)
	}
	if len(sd.gear) != 0 || len(sd.potions) != 1 {
		t.Errorf(
			"gear %v and potions %v; want no gear and a stack of potions, to fill the HP its points raise",
			sd.gear,
			sd.potions,
		)
	}
}

// points is a plan's skill points as the admin API reads them back.
func points(sd seed) map[string]int {
	out := map[string]int{}
	for id, n := range sd.skills {
		out[id] = int(n)
	}
	return out
}

func TestEachTestersSkillBarIsItsKeyableSkillsMainFirstThenChainRoots(t *testing.T) {
	data := gamedatatest.Shipped(t)
	for _, tr := range testers {
		t.Run(tr.username, func(t *testing.T) {
			sd, err := plan(data, tr)
			if err != nil {
				t.Fatal(err)
			}
			skills := points(sd)
			bar, ok := barToSet(data, sd.class, sd.main, skills, make([]string, 8)) // the server's bar of eight keys
			if tr.stage == fresh {
				if ok {
					t.Fatalf("a level-1 character with no skill points gets the bar %v", bar)
				}
				return
			}
			if !ok || len(bar) != 8 || bar[0] != sd.main {
				t.Fatalf("bar %v (set %v); want eight keys led by its main skill %s", bar, ok, sd.main)
			}
			roots := map[string]bool{}
			for _, ch := range sd.class.Chains {
				roots[ch.Root] = true
			}
			fits := func(id string) bool {
				sk, _ := data.Skill(id)
				own := sk.Effect != gamedata.DamageEffect ||
					sk.Stages[sk.StageAt(skills[id])].Damage == sd.class.Attack.Damage
				return skills[id] > 0 && sk.Kind == gamedata.Active && sd.class.Keyable(id) && own
			}
			keyable, lastRoot, firstOther := 0, -1, len(bar)
			for id := range skills {
				if fits(id) {
					keyable++
				}
			}
			for i, id := range bar {
				if id == "" {
					if i < keyable {
						t.Errorf("key %d left empty with %d skills to fill it: %v", i+1, keyable, bar)
					}
					continue
				}
				if !fits(id) || slices.Index(bar, id) != i {
					t.Errorf("key %d holds %s: a passive, a follow-up, unlearned, the other damage or twice", i+1, id)
				}
				switch {
				case i == 0:
				case roots[id]:
					lastRoot = i
				default:
					firstOther = min(firstOther, i)
				}
			}
			if lastRoot > firstOther {
				t.Errorf("a chain root after another skill: %v", bar)
			}
			t.Logf("%s: %v", sd.class.ID, bar)
		})
	}
}

func TestASkillBarGoesMainSkillChainRootsThenItsClasssActivesThenTheOnesAbove(t *testing.T) {
	data := gamedatatest.Shipped(t)
	warrior, _ := data.Class("warrior")
	// lunge and iron_body are follow-ups here, toughness a passive, spark magic, charge unlearned
	skills := map[string]int{
		"slash_blast": 5,
		"strike":      3,
		"war_cry":     1,
		"taunt":       1,
		"throw":       1,
		"spark":       1,
		"iron_body":   1,
		"toughness":   1,
		"lunge":       1,
		"charge":      0,
	}
	bar, ok := barToSet(data, warrior, "slash_blast", skills, make([]string, 8))
	if want := []string{
		"slash_blast",
		"strike",
		"war_cry",
		"taunt",
		"throw",
		"",
		"",
		"",
	}; !ok ||
		!slices.Equal(bar, want) {
		t.Fatalf("bar %v (set %v); want %v", bar, ok, want)
	}
}

func TestASkillBarArrangedAlreadyIsKept(t *testing.T) {
	data := gamedatatest.Shipped(t)
	warrior, _ := data.Class("warrior")
	if bar, ok := barToSet(
		data,
		warrior,
		"slash_blast",
		map[string]int{"slash_blast": 5, "taunt": 1},
		[]string{"", "", "taunt", "", "", "", "", ""},
	); ok {
		t.Fatalf("a bar with a key set is replaced by %v", bar)
	}
}

func TestTheNewTesterIsLeftAsCreated(t *testing.T) {
	data := gamedatatest.Shipped(t)
	sd, err := plan(data, testerNamed(t, "test_new"))
	if err != nil {
		t.Fatal(err)
	}
	if sd.level != 1 || sd.class.ID != data.StartClass().ID || sd.unspent != 0 || len(sd.skills) != 0 ||
		len(sd.quests) != 0 ||
		len(sd.gear) != 0 ||
		sd.forge != nil {
		t.Errorf("%+v; want a Beginner at level 1 with nothing more but its waypoints", sd)
	}
}

// Every tester, the new one too, finds every waypoint of the regions the world leads to, and none of the test region's, which nothing leads to: from the data, each once, and none but the data's.
func TestEveryTesterFindsEveryShippedWaypointAndNoTestRegionOne(t *testing.T) {
	data := gamedatatest.Shipped(t)
	var want, test []string
	for _, m := range data.Maps() {
		for _, w := range m.Waypoints {
			if m.ID == "test_region" {
				test = append(test, w.ID)
			} else if m.Kind == gamedata.Region {
				want = append(want, w.ID)
			}
		}
	}
	if len(want) < 20 || len(test) == 0 {
		t.Fatalf(
			"%d shipped waypoints and %d of the test region in the data; the check has nothing to hold",
			len(want),
			len(test),
		)
	}
	for _, tr := range testers {
		t.Run(tr.username, func(t *testing.T) {
			sd, err := plan(data, tr)
			if err != nil {
				t.Fatal(err)
			}
			got := slices.Clone(sd.waypoints)
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("found %v; want every waypoint of the shipped regions, %v", got, want)
			}
			for _, w := range test {
				if slices.Contains(sd.waypoints, w) && !slices.Contains(want, w) {
					t.Errorf("found %s, a waypoint of the test region", w)
				}
			}
			if len(slices.Compact(got)) != len(got) {
				t.Errorf("a waypoint listed twice in %v", got)
			}
		})
	}
}

func TestOnlyALocalServerIsSeededUnlessRemote(t *testing.T) {
	for url, want := range map[string]bool{
		"http://localhost:8080": true, "http://127.0.0.1:48080": true, "http://[::1]:8080": true,
		"http://finga:8080":         true, // a Compose service on the stack's own network
		"https://finga.example.com": false, "http://10.0.0.5:8080": false, "not a url\x7f": false,
	} {
		if got := local(url); got != want {
			t.Errorf("local(%q) = %v; want %v", url, got, want)
		}
	}
}

func TestGearIsWornWhereItsSlotDoesntHoldItAlready(t *testing.T) {
	gear := []piece{
		{template: "knight_sword", slot: "weapon"},
		{template: "silver_ring", slot: "ring_1"},
		{template: "silver_ring", slot: "ring_2"},
		{template: "knight_helm", slot: "hat"},
	}
	items := []adminapi.Item{
		{ID: "club", Template: "wooden_club", EquipSlot: "weapon"}, // a starter worn in its slot
		{ID: "sword", Template: "knight_sword"},
		{ID: "ring-a", Template: "silver_ring", EquipSlot: "ring_1"},
		{ID: "ring-b", Template: "silver_ring"},
	}
	got := toWear(items, gear)
	want := []wearing{{item: "sword", slot: "weapon"}, {item: "ring-b", slot: "ring_2"}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("wear %v; want %v (the helm isn't in the bag)", got, want)
	}
}

func TestRefusalsAreTheGamesOwnCodes(t *testing.T) {
	raw, err := os.ReadFile("../../../testdata/errors/codes.json")
	if err != nil {
		t.Fatal(err)
	}
	type entry struct {
		Code int32  `json:"code"`
		Name string `json:"name"`
	}
	var codes []entry
	if err := json.Unmarshal(raw, &codes); err != nil {
		t.Fatal(err)
	}
	for _, want := range []entry{{rateLimited, "RATE_LIMITED"}, {hpFull, "HP_FULL"}} {
		if !slices.Contains(codes, want) {
			t.Errorf("code %d is not the game's %s", want.Code, want.Name)
		}
	}
}

// A tester drinks from its stack until the world refuses a potion at full HP, and stops on any other refusal.
func TestTopUpDrinksUntilTheWorldSaysHPIsFull(t *testing.T) {
	stack := []piece{{template: "white_potion", quantity: 100}}
	bag := []adminapi.Item{
		{ID: "worn", Template: "white_potion", EquipSlot: "ring_1"},
		{ID: "stack", Template: "white_potion"},
	}
	drinker := func(fullAfter int, other error) (func(context.Context, proto.Message) error, *[]string) {
		var used []string
		return func(_ context.Context, m proto.Message) error {
			u := m.(*clientv1.UseItem) //nolint:forcetypeassert // topUp sends nothing else
			if len(used) == fullAfter {
				return refused{command: "UseItem", code: hpFull}
			}
			used = append(used, u.GetItemId()+"/"+u.GetTemplate())
			return other
		}, &used
	}
	do, used := drinker(3, nil)
	if n, err := topUp(
		t.Context(),
		do,
		bag,
		stack,
	); n != 3 || err != nil || len(*used) != 3 ||
		(*used)[0] != "stack/white_potion" {
		t.Errorf("drank %d (%v) from %v; want 3 from the bag's stack", n, err, *used)
	}
	if n, err := topUp(t.Context(), do, nil, stack); n != 0 || err != nil {
		t.Errorf("drank %d (%v) with no potion in the bag; want none", n, err)
	}
	do, _ = drinker(maxDrinks+1, nil)
	if _, err := topUp(t.Context(), do, bag, stack); err == nil {
		t.Errorf("no error after %d potions without full HP", maxDrinks)
	}
	gone := errors.New("the connection closed")
	do, _ = drinker(3, gone)
	if n, err := topUp(t.Context(), do, bag, stack); n != 0 || !errors.Is(err, gone) {
		t.Errorf("drank %d with %v; want the first error back", n, err)
	}
}

func TestEveryTesterUnlocksEveryPieceInTheData(t *testing.T) {
	data := gamedatatest.Shipped(t)
	var want []string
	for _, p := range data.Pieces() {
		want = append(want, p.ID)
	}
	if len(want) < 20 {
		t.Fatalf("%d pieces in the data; the check has nothing to hold", len(want))
	}
	for _, tr := range testers {
		t.Run(tr.username, func(t *testing.T) {
			sd, err := plan(data, tr)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(sd.pieces, want) {
				t.Errorf(
					"unlocks %d pieces; want every one of the data's %d, whatever its source",
					len(sd.pieces),
					len(want),
				)
			}
		})
	}
}

// enhancement.md section 7: every tester is stocked to try the forge: 100,000 gold, 50 of each whetstone and 20 spirit essences, read from the data.
func TestEveryTesterIsStockedForTheForgeFromTheData(t *testing.T) {
	data := gamedatatest.Shipped(t)
	want := []material{
		{"rough_whetstone", 50},
		{"fine_whetstone", 50},
		{"starsteel_whetstone", 50},
		{"spirit_essence", 20},
	}
	for _, tr := range testers {
		sd, err := plan(data, tr)
		if err != nil {
			t.Fatal(err)
		}
		if tr.stage == fresh {
			continue // a new player's start, pinned in TestTheNewTesterIsLeftAsCreated
		}
		if sd.forge == nil || sd.forge.gold != 100_000 || !slices.Equal(sd.forge.materials, want) {
			t.Errorf("%s: forge %+v; want 100000 gold and %v", tr.username, sd.forge, want)
		}
	}
}

func TestTheForgeKitIsToppedUpNeverPastItAndAWornWeaponIsRaisedOnce(t *testing.T) {
	data := gamedatatest.Shipped(t)
	kit := forgeKit(data)
	worn := adminapi.Item{ID: "club", Template: "wooden_club", Quantity: 1, EquipSlot: "weapon"}
	stones := func(template string, n int) adminapi.Item {
		return adminapi.Item{ID: "i-" + template, Template: template, Quantity: n}
	}
	full := []adminapi.Item{
		{ID: "club", Template: "wooden_club", Quantity: 1, EquipSlot: "weapon", Enhancement: 15},
		{ID: "spare", Template: "wooden_club", Quantity: 1},
		stones(
			"rough_whetstone",
			50,
		),
		stones("fine_whetstone", 70),
		stones("starsteel_whetstone", 50),
		stones("spirit_essence", 20),
	}
	if got := forgeStepsFor(data, kit, 100_000, full); !got.none() {
		t.Errorf("a stocked tester: %+v; want nothing, a second run changing nothing", got)
	}
	got := forgeStepsFor(
		data,
		kit,
		99_990,
		[]adminapi.Item{worn, stones("rough_whetstone", 18), stones("spirit_essence", 3), stones("spirit_essence", 4)},
	)
	if got.gold != 10 || !slices.Equal(got.raise, []string{"club"}) || !got.spare || got.spareOf != "wooden_club" {
		t.Errorf("a tester short of the kit: %+v", got)
	}
	want := []restock{
		{material{"rough_whetstone", 32}, 18},
		{material{"fine_whetstone", 50}, 0},
		{material{"starsteel_whetstone", 50}, 0},
		{material{"spirit_essence", 13}, 7},
	}
	if !slices.Equal(got.stock, want) {
		t.Errorf(
			"restock %+v; want %+v (the essence in two stacks counted together; none past 50 and 20)",
			got.stock,
			want,
		)
	}
	if forgeStepsFor(data, kit, 200_000, full).gold != 0 {
		t.Error("gold past the amount was credited")
	}
	if g := forgeStepsFor(data, kit, 0, []adminapi.Item{stones("rough_whetstone", 50)}); g.spare || len(g.raise) != 0 {
		t.Errorf("no weapon worn: %+v; want no spare to copy and nothing to raise", g)
	}
}

// A tester with no forge kit gets no forge step at all: a new player's start with a worn +0 weapon and no spare is left as it is, not raised and not given a spare, though a kit's steps would do both.
func TestATesterWithNoForgeKitGetsNoForgeSteps(t *testing.T) {
	data := gamedatatest.Shipped(t)
	worn := []adminapi.Item{{ID: "club", Template: "wooden_club", Quantity: 1, EquipSlot: "weapon"}}
	fresh, err := plan(data, testerNamed(t, "test_new"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fresh.forgeFor(data, 0, worn); !got.none() {
		t.Fatalf("the new tester over a worn +0 weapon: %+v; want nothing", got)
	}
	capped, err := plan(data, testerNamed(t, "test_warrior"))
	if err != nil {
		t.Fatal(err)
	}
	if got := capped.forgeFor(data, 0, worn); got.none() || len(got.raise) != 1 || !got.spare {
		t.Fatalf("a capped tester over the same: %+v; want the weapon raised and a spare", got)
	}
}

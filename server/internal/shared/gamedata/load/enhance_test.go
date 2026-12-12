package load_test

import (
	"math"
	"testing"

	"finga/internal/shared/gamedata"
	"finga/internal/shared/gamedata/gamedatatest"
)

// enhancement.md section 2: the costs, chances and shares the data holds, as the design's tables give them.
func TestShippedEnhancementIsTheDesignsTables(t *testing.T) {
	e := gamedatatest.Shipped(t).Enhance()
	success := []int{100, 95, 90, 85, 80, 70, 60, 50, 45, 40, 30, 25, 20, 15, 10}
	broke := []int{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 5, 10, 15, 20, 25}
	for i, lv := range e.Levels {
		if lv.Success != success[i] || lv.Break != broke[i] {
			t.Errorf(
				"+%d: success %d%% and break %d%%; want %d%% and %d%%",
				i+1,
				lv.Success,
				lv.Break,
				success[i],
				broke[i],
			)
		}
	}
	for level, want := range map[int]int{1: 3, 5: 15, 6: 19, 10: 35, 11: 41, 15: 65} {
		if got := e.Bonus(100, level); got != want {
			t.Errorf("+%d adds %d to a rolled 100; want %d", level, got, want)
		}
	}
	if got := e.Bonus(17, 3); got != 1 {
		t.Errorf("+3 adds %d to a rolled 17; want 9%% rounded down to 1", got)
	}
	if got := e.Bonus(50, 0); got != 0 {
		t.Errorf("+0 adds %d; want none", got)
	}
}

func TestATryCostsByTheWeaponsLevelAndTheLevelTried(t *testing.T) {
	e := gamedatatest.Shipped(t).Enhance()
	for _, c := range []struct {
		weapon, from int
		gold         int64
		stone        string
		stones       int
		essence      bool
	}{
		{1, 0, 20, "rough_whetstone", 1, false},        // a level-1 weapon's +1 costs 20
		{30, 14, 9000, "starsteel_whetstone", 5, true}, // a level-30 weapon's +15 costs 9,000
		{13, 3, 13 * 20 * 4, "rough_whetstone", 2, false},
		{14, 9, 14 * 20 * 10, "fine_whetstone", 4, false},
		{21, 10, 21 * 20 * 11, "fine_whetstone", 4, true}, // from +11 a spirit essence
		{22, 6, 22 * 20 * 7, "starsteel_whetstone", 3, false},
	} {
		got, ok := e.TryFor(c.weapon, c.from)
		if !ok || got.Gold != c.gold || got.Stone != c.stone || got.Stones != c.stones || got.Essence != c.essence ||
			got.To != c.from+1 {
			t.Errorf(
				"a level-%d weapon from +%d: %+v, %v; want %d gold, %d of %s, essence %v",
				c.weapon,
				c.from,
				got,
				ok,
				c.gold,
				c.stones,
				c.stone,
				c.essence,
			)
		}
	}
	for _, from := range []int{-1, gamedata.MaxEnhancement, 40} {
		if _, ok := e.TryFor(10, from); ok {
			t.Errorf("a try from +%d; want none", from)
		}
	}
	if _, ok := e.TryFor(31, 0); ok {
		t.Error("a try for a level-31 weapon; no grade takes it")
	}
}

// Every shipped weapon has a whetstone grade and every grade's items exist, so no weapon is left that can't be tried.
func TestEveryShippedWeaponLevelHasAGrade(t *testing.T) {
	data := gamedatatest.Shipped(t)
	e := data.Enhance()
	for _, it := range data.Items() {
		if it.Tab != gamedata.Equip || it.Slot != gamedata.Weapon {
			continue
		}
		if _, ok := e.TryFor(it.MinLevel, 0); !ok {
			t.Errorf("%s, a level-%d weapon, has no whetstone grade", it.ID, it.MinLevel)
		}
	}
	for _, g := range e.Grades {
		if _, ok := data.Item(g.Item); !ok {
			t.Errorf("grade item %s is no item", g.Item)
		}
	}
}

// enhancement.md section 6: a blacksmith stands in each region's main town, beside its broker, and nowhere else.
func TestABlacksmithStandsInEachMainTownBesideItsBroker(t *testing.T) {
	data := gamedatatest.Full(t)
	smiths := map[string]gamedata.NPC{}
	for _, n := range data.NPCs() {
		if n.Blacksmith {
			if _, twice := smiths[n.MapID]; twice {
				t.Errorf("two blacksmiths in %s", n.MapID)
			}
			smiths[n.MapID] = n
		}
	}
	if len(smiths) != 3 {
		t.Fatalf("blacksmiths in %d regions; want Willowmere, Sunreach and Hoarfell", len(smiths))
	}
	for _, n := range data.NPCs() {
		if !n.Broker {
			continue
		}
		s, ok := smiths[n.MapID]
		if !ok {
			t.Errorf("%s has a broker, %s, and no blacksmith", n.MapID, n.ID)
			continue
		}
		m, _ := data.Map(n.MapID)
		if !m.TownAreaAt(s.At.X, s.At.Z) {
			t.Errorf("blacksmith %s stands outside its town", s.ID)
		}
		if d := math.Hypot(s.At.X-n.At.X, s.At.Z-n.At.Z); d > 15 {
			t.Errorf("blacksmith %s stands %.1f m from the broker %s; want them in one square", s.ID, d, n.ID)
		}
	}
}

// enhancement.md section 6: every mob of a region, and of the places below it, drops that region's whetstone; an elite adds a spirit essence, and a field boss's box holds five stones and an essence half the time.
func TestEveryRegionsMobsDropItsWhetstoneAndEliteAndBossesTheMore(t *testing.T) {
	data := gamedatatest.Full(t)
	grade := map[string]string{
		"willowmere": "rough_whetstone",
		"sunreach":   "fine_whetstone",
		"hoarfell":   "starsteel_whetstone",
	}
	essence := data.Enhance().Essence.Item
	dropOf := func(mob gamedata.Mob, item string) (gamedata.Drop, bool) {
		for _, d := range mob.Drops {
			if d.Item == item {
				return d, true
			}
		}
		return gamedata.Drop{}, false
	}
	checked := map[string]bool{}
	check := func(region, id string) {
		stone, ok := grade[region]
		mob, found := data.Mob(id)
		if !ok || !found || checked[region+id] {
			return
		}
		checked[region+id] = true
		d, has := dropOf(mob, stone)
		switch {
		case !has:
			t.Errorf("%s in %s drops no %s", id, region, stone)
		case mob.Boss && (d.Chance != 1 || d.Min != 5 || d.Max != 5):
			t.Errorf("boss %s drops %+v of %s; want five, always", id, d, stone)
		case mob.Elite && !mob.Boss && d.Chance != 0.8:
			t.Errorf(
				"elite %s drops %s at %v; want about 1 elite kill in 4 (0.8 of a pouch of a third)",
				id,
				stone,
				d.Chance,
			)
		case !mob.Elite && !mob.Boss && d.Chance != 0.5:
			t.Errorf(
				"%s drops %s at %v; want about 1 kill in 12 (0.5 of a pouch of a sixth; an elite's is 1.6 times it, as the balance test holds elites to about twice the gear they share)",
				id,
				stone,
				d.Chance,
			)
		}
		e, has := dropOf(mob, essence)
		switch {
		case mob.Boss && (!has || e.Chance != 0.5):
			t.Errorf("boss %s drops %+v of the essence; want half the time", id, e)
		case mob.Elite && !mob.Boss && (!has || e.Chance != 0.03):
			t.Errorf("elite %s drops %+v of the essence; want about 1 kill in 100", id, e)
		case !mob.Elite && !mob.Boss && has:
			t.Errorf("normal mob %s drops the spirit essence", id)
		}
	}
	for _, m := range data.Maps() {
		region := m.ID
		if m.Under != "" {
			region = m.Under
		}
		for _, s := range m.Spawns {
			check(region, s.Mob)
		}
		for _, a := range m.Areas {
			if a.Boss != nil {
				check(region, a.Boss.Mob)
			}
		}
	}
	if len(checked) < 40 {
		t.Fatalf("%d mobs checked; the check has nothing to hold", len(checked))
	}
	for _, stone := range grade {
		any := false
		for _, mob := range data.Mobs() {
			_, has := dropOf(mob, stone)
			any = any || has
		}
		if !any {
			t.Errorf("no mob drops %s", stone)
		}
	}
}

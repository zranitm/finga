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
			t.Errorf("+%d: success %d%% and break %d%%; want %d%% and %d%%", i+1, lv.Success, lv.Break, success[i], broke[i])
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
		if !ok || got.Gold != c.gold || got.Stone != c.stone || got.Stones != c.stones || got.Essence != c.essence || got.To != c.from+1 {
			t.Errorf("a level-%d weapon from +%d: %+v, %v; want %d gold, %d of %s, essence %v", c.weapon, c.from, got, ok, c.gold, c.stones, c.stone, c.essence)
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

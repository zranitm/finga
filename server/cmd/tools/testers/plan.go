package main

import (
	"fmt"
	"slices"

	"finga/cmd/tools/internal/spend"
	"finga/internal/handler/adminapi"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
)

// stage is how far a test character is taken.
type stage int

const (
	fresh      stage = iota // level 1, as created
	promotable              // at its class's promotion level with every condition met, its trial done but not handed in, with potions
	capped                  // at the level cap, promoted, in the best gear it can wear, with potions
)

// tester is one test account and its one character, named for its class.
type tester struct {
	username string
	name     string
	// future is the first class it is, or is ready to become.
	future kernel.Class
	stage  stage
}

// testers are the accounts make testers keeps on a stack.
var testers = []tester{
	{username: "test_warrior", name: "TestWarrior", future: "warrior", stage: capped},
	{username: "test_thief", name: "TestThief", future: "thief", stage: capped},
	{username: "test_bowman", name: "TestBowman", future: "bowman", stage: capped},
	{username: "test_magician", name: "TestMagician", future: "magician", stage: capped},
	{username: "test_promote", name: "TestPromote", future: "warrior", stage: promotable},
	{username: "test_new", name: "TestNew", stage: fresh},
}

// piece is an item a seed gives: worn in slot, or in the bag when slot is empty.
type piece struct {
	template string
	slot     string
	quantity int
	roll     *progression.ItemStats
}

// seed is what a test character is given: its progression, written as the world saves it, then the points it spends and the items it wears, as a player would.
type seed struct {
	class  gamedata.Class
	level  int
	hp     int
	energy int
	quests []adminapi.Quest
	// waypoints are every one of the regions a player reaches from the start, found.
	waypoints []string
	// pieces are every wardrobe piece in the data, whatever its source, unlocked.
	pieces []string
	// forge is what the forge takes and a weapon at the top level: gold and materials topped up, the worn weapon at +15.
	forge *forgeSeed // nil for a tester left as a new player's start: the forge steps are none, whatever it holds
	// unspent and unspentSkills are the level's points, which stats and skills then spend.
	unspent, unspentSkills int
	stats                  gamedata.Stats
	skills                 map[string]int32
	// main is the skill its spare points go to, first on its skill bar.
	main          string
	gear, potions []piece
}

// plan works out a tester's seed from the game data: points as the bots spend them, the promotion's trial, a stack of the best potions, and for a capped one the best gear per slot.
func plan(data *gamedata.Data, t tester) (seed, error) {
	start := data.StartClass()
	if t.stage == fresh {
		return seed{class: start, level: 1, waypoints: shippedWaypoints(data), pieces: allPieces(data)}, nil
	}
	future, ok := data.Class(t.future)
	if !ok || future.Promotion.Level < 1 {
		return seed{}, fmt.Errorf("%s: no promotion to %q in the data", t.username, t.future)
	}
	s := seed{
		class:     start,
		level:     future.Promotion.Level,
		waypoints: shippedWaypoints(data),
		pieces:    allPieces(data),
		forge:     kit(data),
	}
	if t.stage == capped {
		s.class, s.level = future, data.LevelCap()
	}
	rules := data.StatRules()
	s.unspent = (s.level - 1) * rules.PointsPerLevel
	s.stats = spend.Stats(s.unspent, start.BaseStats, future.Promotion.Stats, future.AutoAssign)
	own := progression.AddStats(start.BaseStats, s.stats)

	// Skill points go as a bot's do: the levels before the promotion toward it and a point into each skill they open, the rest into the class's first skill.
	reached := min(s.level, future.Promotion.Level)
	before := (reached - 1) * rules.SkillPointsPerLevel
	s.skills = spend.Skills(
		int32(before),
		nil,
		future.Promotion.Skills,
		spend.Opened(data, start.ID, reached),
		spend.MainSkill(future, false),
	) //nolint:gosec // points are small
	if s.class.ID == future.ID {
		after := spend.Skills(
			int32((s.level-future.Promotion.Level)*rules.SkillPointsPerLevel),
			s.skills,
			nil,
			spend.Opened(data, future.ID, s.level),
			spend.MainSkill(future, true),
		) //nolint:gosec // points are small
		for id, n := range after {
			s.skills[id] += n
		}
	}
	s.unspentSkills = (s.level - 1) * rules.SkillPointsPerLevel
	s.main = spend.MainSkill(future, s.class.ID == future.ID)

	for _, id := range future.Promotion.Quests {
		q, ok := data.Quest(id)
		if !ok {
			return seed{}, fmt.Errorf("%s: no quest %q in the data", t.username, id)
		}
		if t.stage == capped {
			s.quests = append(s.quests, adminapi.Quest{ID: id, Status: "finished", TimesFinished: 1})
			continue
		}
		done := make([]int, len(q.Objectives))
		for k, o := range q.Objectives {
			done[k] = o.Count
		}
		s.quests = append(s.quests, adminapi.Quest{ID: id, Status: "active", Progress: done})
	}

	// Full HP as the world allows at the first join, before a point is spent or gear worn; play drinks potions up to the max those raise. Full energy too, so skills work at once.
	d := progression.DeriveStats(rules, s.class.ID, s.level, start.BaseStats, progression.ItemStats{})
	s.hp, s.energy = d.MaxHP, data.Energy().Max
	if t.stage == capped {
		s.gear = gearFor(data, s.level, s.class, own)
	}
	s.potions = potions(data)
	return s, nil
}

// barToSet is the skill bar to give a character whose keys are all empty, from the skills it has points in: its main skill, then its class's chain roots in their order, then its other actives, its own class's before those of the classes above it, each in file order.
// Only an active skill that may sit on a key of its own goes, never a passive or a follow-up, nor one dealing the other damage than the class's attack, as a Magician's strike would; false when the character has a bar already or nothing to put on one.
func barToSet(
	data *gamedata.Data,
	class gamedata.Class,
	main string,
	skills map[string]int,
	current []string,
) ([]string, bool) {
	if slices.ContainsFunc(current, func(s string) bool { return s != "" }) {
		return nil, false
	}
	var order []string
	add := func(id string) {
		sk, ok := data.Skill(id)
		if !ok || skills[id] == 0 || sk.Kind != gamedata.Active || !class.Keyable(id) || slices.Contains(order, id) {
			return
		}
		if sk.Effect == gamedata.DamageEffect && sk.Stages[sk.StageAt(skills[id])].Damage != class.Attack.Damage {
			return
		}
		order = append(order, id)
	}
	add(main)
	for _, ch := range class.Chains {
		add(ch.Root)
	}
	for _, id := range class.Line {
		if c, ok := data.Class(id); ok {
			for _, skill := range c.Skills {
				add(skill)
			}
		}
	}
	if len(order) == 0 {
		return nil, false
	}
	bar := make([]string, len(current))
	copy(bar, order)
	return bar, true
}

// gearFor is the best item each equip slot can take: the highest level band the character meets, then the most stars, then the first in the file; rolled at the middle of each range, as a trainer's gift is.
func gearFor(data *gamedata.Data, level int, class gamedata.Class, own gamedata.Stats) []piece {
	var out []piece
	for _, slot := range data.EquipSlots() {
		var best *gamedata.Item
		for _, it := range data.Items() {
			if it.Tab != gamedata.Equip || it.Slot != slot.Kind ||
				progression.Meets(it, level, class, own) != progression.NothingUnmet {
				continue
			}
			if best == nil || it.MinLevel > best.MinLevel || (it.MinLevel == best.MinLevel && it.Stars > best.Stars) {
				best = &it
			}
		}
		if best != nil {
			roll := progression.Rolled(best.Rolls, func(r gamedata.Range) int { return (r.Min + r.Max) / 2 })
			out = append(out, piece{template: best.ID, slot: slot.ID, quantity: 1, roll: &roll})
		}
	}
	return out
}

// potions are a full stack of the potion that heals the most HP.
func potions(data *gamedata.Data) []piece {
	var best *gamedata.Item
	for _, it := range data.Items() {
		if it.Usable() && (best == nil || it.HealHP > best.HealHP) {
			best = &it
		}
	}
	if best == nil {
		return nil
	}
	return []piece{{template: best.ID, quantity: best.MaxStack}}
}

// allPieces is every piece of the wardrobe, in the data's order, read from the data so a new piece unlocks on the next run.
func allPieces(data *gamedata.Data) []string {
	var out []string
	for _, p := range data.Pieces() {
		out = append(out, p.ID)
	}
	return out
}

// shippedWaypoints is every waypoint of the regions a player reaches from the start by gates, in the data's order: the shipped regions and their places below, never the test region or any other nothing leads to.
func shippedWaypoints(data *gamedata.Data) []string {
	reached := map[string]bool{data.StartTown().ID: true}
	for grew := true; grew; {
		grew = false
		for _, m := range data.Maps() {
			if !reached[m.ID] {
				continue
			}
			for _, p := range m.Portals {
				if !reached[p.TargetMap] {
					reached[p.TargetMap], grew = true, true
				}
			}
		}
	}
	var ids []string
	for _, m := range data.Maps() {
		if reached[m.ID] {
			for _, w := range m.Waypoints {
				ids = append(ids, w.ID)
			}
		}
	}
	return ids
}

// forgeSeed is what a tester holds to try the forge (enhancement.md section 7): gold and each material topped up to an amount, never past it, and its worn weapon at the highest level.
type forgeSeed struct {
	gold      int64
	materials []material
}

// material is an item a tester is topped up to.
type material struct {
	item  string
	count int
}

// The amounts a tester holds: gold, each grade's whetstone and the spirit essence.
const (
	forgeGold     = 100_000
	forgeStones   = 50
	forgeEssences = 20
)

// kit is forgeKit as a pointer, for a tester that has one.
func kit(data *gamedata.Data) *forgeSeed {
	k := forgeKit(data)
	return &k
}

// forgeFor is what a seed's character still lacks of its forge kit: nothing at all when it has none, whatever it wears and holds.
func (sd seed) forgeFor(data *gamedata.Data, gold int64, items []adminapi.Item) forgeSteps {
	if sd.forge == nil {
		return forgeSteps{}
	}
	return forgeStepsFor(data, *sd.forge, gold, items)
}

// forgeKit is the gold, a stack of every whetstone grade and of the essence, read from the data so a new grade is stocked on the next run.
func forgeKit(data *gamedata.Data) forgeSeed {
	rules := data.Enhance()
	k := forgeSeed{gold: forgeGold}
	for _, g := range rules.Grades {
		k.materials = append(k.materials, material{g.Item, forgeStones})
	}
	k.materials = append(k.materials, material{rules.Essence.Item, forgeEssences})
	return k
}

// forgeSteps is what a tester still lacks of the kit, from its wallet and its items: the gold to credit, each material's shortfall with what is held (which keys the grant, so a rerun after nothing changed repeats none), and the worn weapons below the highest level. A spare weapon, a bagged one at +0 to try the forge with, is wanted when none is bagged.
type forgeSteps struct {
	gold    int64
	stock   []restock
	raise   []string
	spare   bool
	spareOf string // the worn weapon's template, which the spare copies
}

type restock struct {
	material
	held int
}

func forgeStepsFor(data *gamedata.Data, k forgeSeed, gold int64, items []adminapi.Item) forgeSteps {
	var s forgeSteps
	s.gold = max(k.gold-gold, 0)
	for _, m := range k.materials {
		held := 0
		for _, it := range items {
			if it.Template == m.item {
				held += it.Quantity
			}
		}
		if held < m.count {
			s.stock = append(s.stock, restock{material{m.item, m.count - held}, held})
		}
	}
	bagged := false
	for _, it := range items {
		tmpl, ok := data.Item(it.Template)
		if !ok || tmpl.Tab != gamedata.Equip || tmpl.Slot != gamedata.Weapon {
			continue
		}
		if it.EquipSlot == "" {
			bagged = true
			continue
		}
		s.spareOf = it.Template
		if it.Enhancement < gamedata.MaxEnhancement {
			s.raise = append(s.raise, it.ID)
		}
	}
	s.spare = !bagged && s.spareOf != ""
	return s
}

func (s forgeSteps) none() bool {
	return s.gold == 0 && len(s.stock) == 0 && len(s.raise) == 0 && !s.spare
}

package gamedata

// MaxEnhancement is the highest level a weapon is enhanced to.
const MaxEnhancement = 15

// Enhance is weapon enhancement's rules (enhance.yaml, enhancement.md): the chances, shares and costs of each try, and the materials.
type Enhance struct {
	GoldRate int64                        // gold a try costs for each level of the weapon and each level tried for
	Levels   [MaxEnhancement]EnhanceLevel // the try for level n is Levels[n-1]
	Grades   []WhetstoneGrade             // the whetstone each weapon level takes
	Essence  Essence                      // the spirit essence the highest tries take
}

// EnhanceLevel is the try for one level.
type EnhanceLevel struct {
	Success int // percent chance of reaching the level
	Break   int // percent chance a failure breaks the weapon; 0 below the first level that can
	Share   int // percent of the weapon's rolled attack this level adds, in all of the levels up to it
	Stones  int // whetstones the try takes
}

// WhetstoneGrade is the whetstone item weapons of levels From to To take.
type WhetstoneGrade struct {
	Item     string
	From, To int
}

// Essence is the item the tries from level From take, one each.
type Essence struct {
	Item string
	From int
}

// Try is what one try costs: gold, whetstones of an item and the essence, and what it can do.
type Try struct {
	To      int    // the level tried for
	Gold    int64  // what the try costs
	Stone   string // the whetstone item
	Stones  int    // how many
	Essence bool   // whether a spirit essence is taken too
	Success int    // percent
	Break   int    // percent chance a failure breaks the weapon
}

// TryFor is the try that takes a weapon of weaponLevel from level from to the next; false when from is not a level one is tried from, or no grade takes the weapon's level.
func (e Enhance) TryFor(weaponLevel, from int) (Try, bool) {
	if from < 0 || from >= MaxEnhancement {
		return Try{}, false
	}
	to := from + 1
	lv := e.Levels[to-1]
	t := Try{
		To:      to,
		Gold:    int64(weaponLevel) * e.GoldRate * int64(to),
		Stones:  lv.Stones,
		Essence: to >= e.Essence.From,
		Success: lv.Success,
		Break:   lv.Break,
	}
	for _, g := range e.Grades {
		if weaponLevel >= g.From && weaponLevel <= g.To {
			t.Stone = g.Item
			return t, true
		}
	}
	return Try{}, false
}

// Bonus is the attack a weapon at level adds to its rolled attack, its share of it rounded down.
func (e Enhance) Bonus(rolled, level int) int {
	percent := 0
	for i := range min(max(level, 0), MaxEnhancement) {
		percent += e.Levels[i].Share
	}
	return rolled * percent / 100
}

// Enhance is weapon enhancement's rules.
func (d *Data) Enhance() Enhance { return d.p.Enhance }

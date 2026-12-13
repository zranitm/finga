package clientview

import "finga/internal/shared/gamedata"

// Item is an item template as the client reads it, with the stack size the server applies. The keys run in the order the data files give them; a key an item has none of is left out.
type Item struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Tab         string     `json:"tab"`
	Slot        string     `json:"slot,omitempty"`
	Class       string     `json:"class,omitempty"`
	MinLevel    int        `json:"min_level,omitempty"`
	Requires    *Requires  `json:"requires,omitempty"`
	HealHP      int        `json:"heal_hp,omitempty"`
	Stars       int        `json:"stars"`
	Price       int64      `json:"price"`
	Description string     `json:"description"`
	Stats       *ItemRolls `json:"stats,omitempty"`
	MaxStack    int        `json:"max_stack"`
}

// Requires is the least of each primary stat equipment asks of a character.
type Requires struct {
	STR int `json:"str,omitempty"`
	DEX int `json:"dex,omitempty"`
	INT int `json:"int,omitempty"`
	AGI int `json:"agi,omitempty"`
	VIT int `json:"vit,omitempty"`
}

// Range is [least, most] of what a stat rolls between.
type Range [2]int

// ItemRolls are the ranges an equipment item's stats roll in; a stat it doesn't give is left out.
type ItemRolls struct {
	STR             *Range `json:"str,omitempty"`
	DEX             *Range `json:"dex,omitempty"`
	INT             *Range `json:"int,omitempty"`
	AGI             *Range `json:"agi,omitempty"`
	VIT             *Range `json:"vit,omitempty"`
	PhysicalAttack  *Range `json:"physical_attack,omitempty"`
	MagicAttack     *Range `json:"magic_attack,omitempty"`
	PhysicalDefense *Range `json:"physical_defense,omitempty"`
	MagicDefense    *Range `json:"magic_defense,omitempty"`
	MaxHP           *Range `json:"max_hp,omitempty"`
	Accuracy        *Range `json:"accuracy,omitempty"`
	Evasion         *Range `json:"evasion,omitempty"`
	CritRate        *Range `json:"crit_rate,omitempty"`
	CritDamage      *Range `json:"crit_damage,omitempty"`
	Penetration     *Range `json:"penetration,omitempty"`
	HPRegen         *Range `json:"hp_regen,omitempty"`
	CooldownSpeed   *Range `json:"cooldown_speed,omitempty"`
	MoveSpeed       *Range `json:"move_speed,omitempty"`
}

// ItemsOf is every item template, in file order, the pieces' items after them.
func ItemsOf(d *gamedata.Data) []Item {
	out := make([]Item, 0, len(d.Items()))
	for _, it := range d.Items() {
		out = append(out, Item{
			ID:          it.ID,
			Name:        it.Name,
			Tab:         string(it.Tab),
			Slot:        string(it.Slot),
			Class:       string(it.Class),
			MinLevel:    it.MinLevel,
			Requires:    requiresOf(it.Requires),
			HealHP:      it.HealHP,
			Stars:       it.Stars,
			Price:       it.Price,
			Description: it.Description,
			Stats:       rollsOf(it.Rolls),
			MaxStack:    it.MaxStack,
		})
	}
	return out
}

// requiresOf is nil for an item that asks none.
func requiresOf(s gamedata.Stats) *Requires {
	if s == (gamedata.Stats{}) {
		return nil
	}
	return &Requires{STR: s.STR, DEX: s.DEX, INT: s.INT, AGI: s.AGI, VIT: s.VIT}
}

// rollsOf is nil for an item that rolls none.
func rollsOf(r gamedata.Rolls) *ItemRolls {
	if r == (gamedata.Rolls{}) {
		return nil
	}
	rng := func(x gamedata.Range) *Range {
		if x == (gamedata.Range{}) {
			return nil
		}
		return &Range{x.Min, x.Max}
	}
	return &ItemRolls{
		STR: rng(r.STR), DEX: rng(r.DEX), INT: rng(r.INT), AGI: rng(r.AGI), VIT: rng(r.VIT),
		PhysicalAttack: rng(r.PhysicalAttack), MagicAttack: rng(r.MagicAttack),
		PhysicalDefense: rng(r.PhysicalDefense), MagicDefense: rng(r.MagicDefense),
		MaxHP: rng(r.MaxHP), Accuracy: rng(r.Accuracy), Evasion: rng(r.Evasion),
		CritRate: rng(r.CritRate), CritDamage: rng(r.CritDamage), Penetration: rng(r.Penetration),
		HPRegen: rng(r.HPRegen), CooldownSpeed: rng(r.CooldownSpeed), MoveSpeed: rng(r.MoveSpeed),
	}
}

// EquipSlot is one of the slots a character wears equipment in.
type EquipSlot struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// EquipSlotsOf is the ten slots, in file order.
func EquipSlotsOf(d *gamedata.Data) []EquipSlot {
	out := make([]EquipSlot, 0, len(d.EquipSlots()))
	for _, s := range d.EquipSlots() {
		out = append(out, EquipSlot{ID: s.ID, Name: s.Name, Kind: string(s.Kind)})
	}
	return out
}

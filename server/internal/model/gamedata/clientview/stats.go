package clientview

import "finga/internal/model/gamedata"

// Stats is stats.yaml as the character window's preview reads it: what each point gives, the curves, the limits
// and each class's bases. A stat a point doesn't give, or a base a class doesn't set, is absent.
type Stats struct {
	PointsPerLevel      int                  `json:"points_per_level"`
	SkillPointsPerLevel int                  `json:"skill_points_per_level"`
	PerPoint            map[string]Gives     `json:"per_point"`
	Diminishing         map[string]StatCurve `json:"diminishing"`
	Hit                 HitCurve             `json:"hit"`
	Limits              StatLimits           `json:"limits"`
	Hardiest            string               `json:"hardiest"`
	Classes             map[string]ClassBase `json:"classes"`
}

// Gives is what one point of a primary stat gives, each flat stat as a rate of the stat.
type Gives struct {
	PhysicalAttack  float64 `json:"physical_attack,omitempty"`
	MagicAttack     float64 `json:"magic_attack,omitempty"`
	PhysicalDefense float64 `json:"physical_defense,omitempty"`
	MagicDefense    float64 `json:"magic_defense,omitempty"`
	MaxHP           float64 `json:"max_hp,omitempty"`
	Accuracy        float64 `json:"accuracy,omitempty"`
	Evasion         float64 `json:"evasion,omitempty"`
	CritDamage      float64 `json:"crit_damage,omitempty"`
	HPRegen         float64 `json:"hp_regen,omitempty"`
}

// StatCurve is a rate with diminishing returns over one primary stat:
// base + (limit − base) × points ÷ (points + k).
type StatCurve struct {
	Stat  string  `json:"stat"`
	Base  float64 `json:"base,omitempty"`
	Limit float64 `json:"limit"`
	K     float64 `json:"k"`
}

// HitCurve is the chance an attack lands: top ÷ (1 + k × (evasion ÷ accuracy)^power).
type HitCurve struct {
	Top   float64 `json:"top"`
	K     float64 `json:"k"`
	Power float64 `json:"power"`
}

// StatLimits are the penetration's limit and the hit chance's lowest and highest.
type StatLimits struct {
	Penetration float64    `json:"penetration"`
	HitChance   [2]float64 `json:"hit_chance"`
}

// ClassBase is a class's base for each flat stat, and what each level adds.
type ClassBase struct {
	PhysicalAttack  *Grow `json:"physical_attack,omitempty" tstype:"Grow"`
	MagicAttack     *Grow `json:"magic_attack,omitempty" tstype:"Grow"`
	PhysicalDefense *Grow `json:"physical_defense,omitempty" tstype:"Grow"`
	MagicDefense    *Grow `json:"magic_defense,omitempty" tstype:"Grow"`
	MaxHP           *Grow `json:"max_hp,omitempty" tstype:"Grow"`
	Accuracy        *Grow `json:"accuracy,omitempty" tstype:"Grow"`
	Evasion         *Grow `json:"evasion,omitempty" tstype:"Grow"`
	CritDamage      *Grow `json:"crit_damage,omitempty" tstype:"Grow"`
	HPRegen         *Grow `json:"hp_regen,omitempty" tstype:"Grow"`
}

// Grow is a stat's base at level 1 and what each later level adds; a zero is absent.
type Grow struct {
	Base     float64 `json:"base,omitempty"`
	PerLevel float64 `json:"per_level,omitempty"`
}

func growOf(g gamedata.Grows) *Grow {
	if g == (gamedata.Grows{}) {
		return nil
	}
	return &Grow{Base: g.Base, PerLevel: g.PerLevel}
}

func givesOf(f gamedata.Flats[float64]) Gives {
	return Gives{
		PhysicalAttack:  f.PhysicalAttack,
		MagicAttack:     f.MagicAttack,
		PhysicalDefense: f.PhysicalDefense,
		MagicDefense:    f.MagicDefense,
		MaxHP:           f.MaxHP,
		Accuracy:        f.Accuracy,
		Evasion:         f.Evasion,
		CritDamage:      f.CritDamage,
		HPRegen:         f.HPRegen,
	}
}

// StatsOf is the stat rules' view.
func StatsOf(d *gamedata.Data) Stats {
	r := d.StatRules()
	curve := func(c gamedata.Curve) StatCurve {
		return StatCurve{Stat: primaryName(c.Stat), Base: c.Base, Limit: c.Limit, K: c.K}
	}
	out := Stats{
		PointsPerLevel:      r.PointsPerLevel,
		SkillPointsPerLevel: r.SkillPointsPerLevel,
		PerPoint: map[string]Gives{
			"str": givesOf(r.PerPoint.STR),
			"dex": givesOf(r.PerPoint.DEX),
			"int": givesOf(r.PerPoint.INT),
			"agi": givesOf(r.PerPoint.AGI),
			"vit": givesOf(r.PerPoint.VIT),
		},
		Diminishing: map[string]StatCurve{
			"crit_rate":      curve(r.Curves.CritRate),
			"cooldown_speed": curve(r.Curves.CooldownSpeed),
			"move_speed":     curve(r.Curves.MoveSpeed),
		},
		Hit:      HitCurve{Top: r.Hit.Top, K: r.Hit.K, Power: r.Hit.Power},
		Limits:   StatLimits{Penetration: r.Penetration, HitChance: [2]float64{r.Hit.Min, r.Hit.Max}},
		Hardiest: string(r.Hardiest),
		Classes:  map[string]ClassBase{},
	}
	for id, f := range r.Classes {
		out.Classes[string(id)] = ClassBase{
			PhysicalAttack:  growOf(f.PhysicalAttack),
			MagicAttack:     growOf(f.MagicAttack),
			PhysicalDefense: growOf(f.PhysicalDefense),
			MagicDefense:    growOf(f.MagicDefense),
			MaxHP:           growOf(f.MaxHP),
			Accuracy:        growOf(f.Accuracy),
			Evasion:         growOf(f.Evasion),
			CritDamage:      growOf(f.CritDamage),
			HPRegen:         growOf(f.HPRegen),
		}
	}
	return out
}

func primaryName(p gamedata.Primary) string {
	return [...]string{"str", "dex", "int", "agi", "vit"}[p]
}

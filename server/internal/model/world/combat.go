package world

// Combat is pure: randomness comes from the caller's Roll, so a fight replays from a seed.

import (
	"math"

	"finga/internal/shared/gamedata"
	"finga/internal/shared/progression"
)

// Roll is a source of uniform numbers in [0, 1).
type Roll interface {
	Float64() float64
}

// Attacker are the attacking side's derived stats and what its attack deals. Rates are fractions.
type Attacker struct {
	Damage         gamedata.DamageType
	PhysicalAttack float64
	MagicAttack    float64
	Accuracy       float64
	CritRate       float64
	CritDamage     float64
	Penetration    float64
}

// Defender are the defending side's derived stats.
type Defender struct {
	PhysicalDefense float64
	MagicDefense    float64
	Evasion         float64
}

// PlayerAttacker is a player's basic attack, of their class's damage type.
func PlayerAttacker(d progression.Derived, damage gamedata.DamageType) Attacker {
	return Attacker{
		Damage: damage, PhysicalAttack: d.PhysicalAttack, MagicAttack: d.MagicAttack,
		Accuracy: d.Accuracy, CritRate: d.CritRate, CritDamage: d.CritDamage, Penetration: d.Penetration,
	}
}

// Times is the attack with both attack stats multiplied by power, as a skill's power multiplies the matching attack.
func (a Attacker) Times(power float64) Attacker {
	a.PhysicalAttack *= power
	a.MagicAttack *= power
	return a
}

// PlayerDefender is a player's side of a mob's touch.
func PlayerDefender(d progression.Derived) Defender {
	return Defender{PhysicalDefense: d.PhysicalDefense, MagicDefense: d.MagicDefense, Evasion: d.Evasion}
}

// MobAttacker is one of a mob's attacks: power times its attack number, of its damage type.
func MobAttacker(m gamedata.Mob, power float64) Attacker {
	a := Attacker{Damage: m.Damage, Accuracy: float64(m.Accuracy)}
	if m.Damage == gamedata.Magic {
		a.MagicAttack = float64(m.Attack) * power
	} else {
		a.PhysicalAttack = float64(m.Attack) * power
	}
	return a
}

// MobDefender is a mob's side of a player's attack.
func MobDefender(m gamedata.Mob) Defender {
	return Defender{
		PhysicalDefense: float64(m.PhysicalDefense),
		MagicDefense:    float64(m.MagicDefense),
		Evasion:         float64(m.Evasion),
	}
}

// Hit is one resolved attack.
type Hit struct {
	Miss   bool
	Crit   bool
	Damage int // 0 on a miss
}

const (
	minVariation = 0.90
	maxVariation = 1.10
	minDamage    = 1
)

// Resolve meets the attack of the attack's damage type with the defense of that type; it draws from r in a fixed order (hit, variation, crit), so replays match.
func Resolve(a Attacker, d Defender, curve gamedata.HitCurve, r Roll) Hit {
	if r.Float64() >= curve.Chance(a.Accuracy, d.Evasion) {
		return Hit{Miss: true}
	}
	return Landed(a, d, r)
}

// Landed is a's hit on d with no MISS roll, as a blow between players lands: its variation and crit drawn from r in that order.
func Landed(a Attacker, d Defender, r Roll) Hit {
	damage := a.against(d, minVariation+(maxVariation-minVariation)*r.Float64())
	hit := Hit{Damage: int(damage)}
	if r.Float64() < a.CritRate {
		hit.Crit = true
		hit.Damage = int(math.Round(damage * (1 + a.CritDamage)))
	}
	return hit
}

// Steady is a's damage on d without the roll, as damage over time deals it: never a MISS or a crit, the variation's middle.
func Steady(a Attacker, d Defender) int { return int(a.against(d, 1)) }

// against is the attack of a's damage type, times variation, through d's defense of that type, at least minDamage.
func (a Attacker) against(d Defender, variation float64) float64 {
	attack, defense := a.PhysicalAttack, d.PhysicalDefense
	if a.Damage == gamedata.Magic {
		attack, defense = a.MagicAttack, d.MagicDefense
	}
	defense *= 1 - a.Penetration
	return math.Max(minDamage, math.Round(attack*variation*100/(100+defense)))
}

// Struck is a body damage lands on, a mob or a player: the freeze it shatters, the shields that take a share, and its HP.
type Struck interface {
	// Shatter ends the statuses a hit breaks, a freeze, and is the hit's factor, 1 for none; a damage over time never calls it.
	Shatter() float64
	// Absorb is damage with what the body's shields took off it; a body with none gives it back.
	Absorb(damage int) int
	// Hurt takes damage off the body's HP, and reports whether it has none left.
	Hurt(damage int) bool
}

// Land is a rolled hit d, on t: the freeze's factor and the caller's scale (1 for none) change its damage, rounded once,
// then the shields take their share and the rest comes off t's HP. It returns d with the damage and the share the shields took,
// and whether t is out of HP.
func Land(d Damage, t Struck, scale float64) (Damage, bool) {
	d.Amount = int(math.Round(float64(float64(d.Amount)*t.Shatter()) * scale))
	return Wear(d, t)
}

// Wear is damage d on t with no roll and no freeze to shatter, as a damage over time deals it: the shields take their share,
// and the rest comes off t's HP. It returns d with the share the shields took, and whether t is out of HP.
func Wear(d Damage, t Struck) (Damage, bool) {
	d.Shielded = d.Amount - t.Absorb(d.Amount)
	return d, t.Hurt(d.Amount - d.Shielded)
}

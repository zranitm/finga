package clientview

import "finga/internal/shared/gamedata"

// Mob is a mob type with its attacks resolved, times in milliseconds, distances in metres and what it doesn't use 0; an attack's index is MobAttacked's.
type Mob struct {
	ID              string      `json:"id"`
	Name            string      `json:"name"`
	Level           int         `json:"level"`
	HP              int         `json:"hp"`
	Attack          int         `json:"attack"`
	Damage          string      `json:"damage"`
	PhysicalDefense int         `json:"physical_defense"`
	MagicDefense    int         `json:"magic_defense"`
	Accuracy        int         `json:"accuracy"`
	Evasion         int         `json:"evasion"`
	Exp             int64       `json:"exp"`
	Speed           float64     `json:"speed"`
	Radius          float64     `json:"radius"`
	Height          float64     `json:"height"`
	Behavior        string      `json:"behavior"`
	Attacks         []MobAttack `json:"attacks"`
	Look            MobLook     `json:"look"`
	Drops           []MobDrop   `json:"drops"`
	Elite           bool        `json:"elite"`
	Boss            bool        `json:"boss"`
	SuperArmor      bool        `json:"super_armor"`
}

// MobAttack is one of a mob's attacks.
type MobAttack struct {
	Name        string        `json:"name"`
	Kind        string        `json:"kind"`
	WindupMs    int64         `json:"windup_ms"`
	TravelMs    int64         `json:"travel_ms"`
	RecoverMs   int64         `json:"recover_ms"`
	CooldownMs  int64         `json:"cooldown_ms"`
	Power       float64       `json:"power"`
	Reach       float64       `json:"reach"`
	Distance    float64       `json:"distance"`
	Spread      float64       `json:"spread"`
	Range       float64       `json:"range"`
	Speed       float64       `json:"speed"`
	Size        float64       `json:"size"`
	Unblockable bool          `json:"unblockable"`
	Status      *MobInflicted `json:"status" tstype:"MobInflicted | null"`
}

// MobInflicted is what an attack puts on the players it hits.
type MobInflicted struct {
	Status string  `json:"status"`
	TimeMs int64   `json:"time_ms"`
	Power  float64 `json:"power"`
}

// MobLook is the model a mob is drawn with, its tint when it has one and its scale.
type MobLook struct {
	Model string  `json:"model"`
	Tint  *int    `json:"tint" tstype:"number | null"`
	Scale float64 `json:"scale"`
}

// MobDrop is an item a kill may leave, Min to Max of it, at Chance.
type MobDrop struct {
	Item   string  `json:"item"`
	Chance float64 `json:"chance"`
	Min    int     `json:"min"`
	Max    int     `json:"max"`
}

// MobsOf is the mobs' view, in file order.
func MobsOf(d *gamedata.Data) []Mob {
	out := make([]Mob, 0, len(d.Mobs()))
	for _, m := range d.Mobs() {
		mob := Mob{
			ID:              m.ID,
			Name:            m.Name,
			Level:           m.Level,
			HP:              m.HP,
			Attack:          m.Attack,
			Damage:          string(m.Damage),
			PhysicalDefense: m.PhysicalDefense,
			MagicDefense:    m.MagicDefense,
			Accuracy:        m.Accuracy,
			Evasion:         m.Evasion,
			Exp:             m.Exp,
			Speed:           m.Speed,
			Radius:          m.Radius,
			Height:          m.Height,
			Behavior:        m.Behavior,
			Attacks:         make([]MobAttack, 0, len(m.Attacks)),
			Look:            MobLook{Model: m.Look.Model, Tint: m.Look.Tint, Scale: m.Look.Scale},
			Drops:           make([]MobDrop, 0, len(m.Drops)),
			Elite:           m.Elite,
			Boss:            m.Boss,
			SuperArmor:      m.SuperArmor,
		}
		for _, a := range m.Attacks {
			attack := MobAttack{
				Name:        a.Name,
				Kind:        string(a.Kind),
				WindupMs:    a.Windup.Milliseconds(),
				TravelMs:    a.Travel.Milliseconds(),
				RecoverMs:   a.Recover.Milliseconds(),
				CooldownMs:  a.Cooldown.Milliseconds(),
				Power:       a.Power,
				Reach:       a.Reach,
				Distance:    a.Distance,
				Spread:      a.Spread,
				Range:       a.Range,
				Speed:       a.Speed,
				Size:        a.Size,
				Unblockable: a.Unblockable,
			}
			if a.Status.Status != "" {
				attack.Status = &MobInflicted{
					Status: a.Status.Status,
					TimeMs: a.Status.Time.Milliseconds(),
					Power:  a.Status.Power,
				}
			}
			mob.Attacks = append(mob.Attacks, attack)
		}
		for _, dr := range m.Drops {
			mob.Drops = append(mob.Drops, MobDrop{Item: dr.Item, Chance: dr.Chance, Min: dr.Min, Max: dr.Max})
		}
		out = append(out, mob)
	}
	return out
}

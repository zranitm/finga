package clientview

import "finga/internal/shared/gamedata"

// Skill is a skill with every stage resolved as the server resolves them, durations in milliseconds, and the class that teaches it, none for a skill no class teaches.
type Skill struct {
	ID            string  `json:"id"`
	Kind          string  `json:"kind"`
	Effect        string  `json:"effect"`
	Class         *string `json:"class" tstype:"string | null"`
	Level         int     `json:"level"`
	BreaksControl bool    `json:"breaks_control"`
	Granted       bool    `json:"granted"`
	Stages        []Stage `json:"stages"`
	Traits        []Trait `json:"traits"`
}

// Stage is a skill from At points on. A part it doesn't have reads null.
type Stage struct {
	At          int           `json:"at"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Icon        string        `json:"icon"`
	Damage      *string       `json:"damage" tstype:"string | null"`
	Shape       *Shape        `json:"shape" tstype:"Shape | null"`
	Energy      int           `json:"energy"`
	CooldownMs  int64         `json:"cooldown_ms"`
	Power       Scaled        `json:"power"`
	Targets     int           `json:"targets"`
	DurationMs  int64         `json:"duration_ms"`
	Bonus       SkillBonus    `json:"bonus"`
	LengthMs    int64         `json:"length_ms"`
	Hit         float64       `json:"hit"`
	Cancel      float64       `json:"cancel"`
	Ready       float64       `json:"ready"`
	Cancelable  bool          `json:"cancelable"`
	Move        *Move         `json:"move" tstype:"Move | null"`
	DodgeMs     int64         `json:"dodge_ms"`
	BlockMs     int64         `json:"block_ms"`
	Status      *SkillInflict `json:"status" tstype:"SkillInflict | null"`
	Push        float64       `json:"push"`
	Hits        *SkillHits    `json:"hits" tstype:"SkillHits | null"`
	ReachParty  bool          `json:"reach_party"`
	OnHit       *SkillInflict `json:"on_hit" tstype:"SkillInflict | null"`
	Shield      *SkillShield  `json:"shield" tstype:"SkillShield | null"`
}

// Trait is one of a skill's two ways to behave; the default's stage is null, the extra's is the skill's last stage with its changes on top.
type Trait struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Stage       *Stage `json:"stage" tstype:"Stage | null"`
}

// Shape is where an action finds its targets, lengths in metres and the angle in degrees; a length it has none of is left out.
type Shape struct {
	Kind   string  `json:"kind"`
	Radius float64 `json:"radius,omitempty"`
	Angle  float64 `json:"angle,omitempty"`
	Height float64 `json:"height,omitempty"`
	Range  float64 `json:"range,omitempty"`
	Width  float64 `json:"width,omitempty"`
	At     string  `json:"at,omitempty"`
	Reach  float64 `json:"reach,omitempty"`
}

// Scaled grows with the points invested in a skill.
type Scaled struct {
	Base     float64 `json:"base"`
	PerPoint float64 `json:"per_point"`
}

// SkillBonus is what a bonus or buff adds for each stat it names.
type SkillBonus struct {
	STR             *Scaled `json:"str,omitempty"`
	DEX             *Scaled `json:"dex,omitempty"`
	INT             *Scaled `json:"int,omitempty"`
	AGI             *Scaled `json:"agi,omitempty"`
	VIT             *Scaled `json:"vit,omitempty"`
	PhysicalAttack  *Scaled `json:"physical_attack,omitempty"`
	MagicAttack     *Scaled `json:"magic_attack,omitempty"`
	PhysicalDefense *Scaled `json:"physical_defense,omitempty"`
	MagicDefense    *Scaled `json:"magic_defense,omitempty"`
	MaxHP           *Scaled `json:"max_hp,omitempty"`
	Accuracy        *Scaled `json:"accuracy,omitempty"`
	Evasion         *Scaled `json:"evasion,omitempty"`
	CritRate        *Scaled `json:"crit_rate,omitempty"`
	CritDamage      *Scaled `json:"crit_damage,omitempty"`
	Penetration     *Scaled `json:"penetration,omitempty"`
	HPRegen         *Scaled `json:"hp_regen,omitempty"`
	CooldownSpeed   *Scaled `json:"cooldown_speed,omitempty"`
	MoveSpeed       *Scaled `json:"move_speed,omitempty"`
}

// Move is how a skill moves its user.
type Move struct {
	Kind     string  `json:"kind"`
	Distance float64 `json:"distance"`
	TimeMs   int64   `json:"time_ms"`
	DelayMs  int64   `json:"delay_ms"`
	Toward   string  `json:"toward"`
	Stop     bool    `json:"stop"`
	Through  bool    `json:"through"`
}

// SkillInflict is a status a skill puts on what it lands on, its power growing with the points.
type SkillInflict struct {
	Status string `json:"status"`
	TimeMs int64  `json:"time_ms"`
	Power  Scaled `json:"power"`
}

// SkillHits repeat a hit Count times, EveryMs apart.
type SkillHits struct {
	Count   int   `json:"count"`
	EveryMs int64 `json:"every_ms"`
}

// SkillShield is a buff's shield, as a multiple of the user's magic attack.
type SkillShield struct {
	Power Scaled `json:"power"`
}

// SkillsOf is the skills' view, in file order.
func SkillsOf(d *gamedata.Data) []Skill {
	out := make([]Skill, 0, len(d.Skills()))
	for _, s := range d.Skills() {
		sk := Skill{
			ID:            s.ID,
			Kind:          string(s.Kind),
			Effect:        string(s.Effect),
			Level:         s.Level,
			BreaksControl: s.BreaksControl,
			Granted:       s.Granted,
			Stages:        make([]Stage, 0, len(s.Stages)),
			Traits:        make([]Trait, 0, len(s.Traits)),
		}
		if s.Class != "" {
			class := string(s.Class)
			sk.Class = &class
		}
		for _, st := range s.Stages {
			sk.Stages = append(sk.Stages, stageOf(st))
		}
		for k, t := range s.Traits {
			tr := Trait{ID: t.ID, Name: t.Name, Description: t.Description}
			if k > 0 { // the default is the skill as its stages write it
				stage := stageOf(t.Stage)
				tr.Stage = &stage
			}
			sk.Traits = append(sk.Traits, tr)
		}
		out = append(out, sk)
	}
	return out
}

func stageOf(st gamedata.Stage) Stage {
	out := Stage{
		At:          st.At,
		Name:        st.Name,
		Description: st.Description,
		Icon:        st.Icon,
		Shape:       shapeOf(st.Shape),
		Energy:      st.Energy,
		CooldownMs:  st.Cooldown.Milliseconds(),
		Power:       scaledOf(st.Power),
		Targets:     st.Targets,
		DurationMs:  st.Duration.Milliseconds(),
		Bonus:       bonusOf(st.Bonus),
		LengthMs:    st.Length.Milliseconds(),
		Hit:         st.Hit,
		Cancel:      st.Cancel,
		Ready:       st.Ready,
		Cancelable:  st.Cancelable,
		Move:        moveOf(st.Move),
		DodgeMs:     st.Dodge.Milliseconds(),
		BlockMs:     st.Block.Milliseconds(),
		Status:      inflictOf(st.Status),
		Push:        st.Push,
		ReachParty:  st.ReachParty,
		OnHit:       inflictOf(st.OnHit),
	}
	if st.Damage != "" {
		damage := string(st.Damage)
		out.Damage = &damage
	}
	if st.Hits != (gamedata.Hits{}) {
		out.Hits = &SkillHits{Count: st.Hits.Count, EveryMs: st.Hits.Every.Milliseconds()}
	}
	if st.Shield != (gamedata.Shield{}) {
		out.Shield = &SkillShield{Power: scaledOf(st.Shield.Power)}
	}
	return out
}

func scaledOf(s gamedata.Scaled) Scaled { return Scaled{Base: s.Base, PerPoint: s.PerPoint} }

// shapeOf is nil for an action with no shape.
func shapeOf(s gamedata.Shape) *Shape {
	if s.Kind == "" {
		return nil
	}
	return &Shape{
		Kind:   string(s.Kind),
		Radius: s.Radius,
		Angle:  s.Angle,
		Height: s.Height,
		Range:  s.Range,
		Width:  s.Width,
		At:     string(s.At),
		Reach:  s.Reach,
	}
}

// moveOf is nil for a skill that doesn't move its user.
func moveOf(m gamedata.Move) *Move {
	if m.Kind == "" {
		return nil
	}
	return &Move{
		Kind:     string(m.Kind),
		Distance: m.Distance,
		TimeMs:   m.Time.Milliseconds(),
		DelayMs:  m.Delay.Milliseconds(),
		Toward:   string(m.Toward),
		Stop:     m.Stop,
		Through:  m.Through,
	}
}

// inflictOf is nil for a skill that puts no status.
func inflictOf(i gamedata.SkillInflict) *SkillInflict {
	if i.Status == "" {
		return nil
	}
	return &SkillInflict{Status: i.Status, TimeMs: i.Time.Milliseconds(), Power: scaledOf(i.Power)}
}

func bonusOf(b gamedata.StatSet[gamedata.Scaled]) SkillBonus {
	sc := func(s gamedata.Scaled) *Scaled {
		if s == (gamedata.Scaled{}) {
			return nil
		}
		return &Scaled{Base: s.Base, PerPoint: s.PerPoint}
	}
	return SkillBonus{
		STR: sc(b.STR), DEX: sc(b.DEX), INT: sc(b.INT), AGI: sc(b.AGI), VIT: sc(b.VIT),
		PhysicalAttack: sc(b.PhysicalAttack), MagicAttack: sc(b.MagicAttack),
		PhysicalDefense: sc(b.PhysicalDefense), MagicDefense: sc(b.MagicDefense),
		MaxHP: sc(b.MaxHP), Accuracy: sc(b.Accuracy), Evasion: sc(b.Evasion),
		CritRate: sc(b.CritRate), CritDamage: sc(b.CritDamage), Penetration: sc(b.Penetration),
		HPRegen: sc(b.HPRegen), CooldownSpeed: sc(b.CooldownSpeed), MoveSpeed: sc(b.MoveSpeed),
	}
}

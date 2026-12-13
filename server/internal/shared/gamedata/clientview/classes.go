package clientview

import "finga/internal/shared/gamedata"

// Class is a class as the client reads it: the tree root first, each with its own chains. Starter items and promotions stay on the server, which shows a trainer's conditions in its dialog.
type Class struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Parent      *string      `json:"parent" tstype:"string | null"`
	Weapon      string       `json:"weapon"` // the kind its weapon looks are
	Look        ClassLook    `json:"look"`
	Attack      ClassAttack  `json:"attack"`
	BaseStats   *Primary     `json:"base_stats" tstype:"Primary | null"`
	AutoAssign  *Primary     `json:"auto_assign" tstype:"Primary | null"`
	Skills      []string     `json:"skills"`
	Chains      []ClassChain `json:"chains"`
}

// ClassLook is the model a class is drawn with and its tint, none when it has no tint.
type ClassLook struct {
	Model string `json:"model"`
	Tint  *int   `json:"tint" tstype:"number | null"`
}

// ClassAttack is a basic attack: its shape's own keys (an arc's radius, angle and height, a shot's range and width), what it deals and its timing, durations in milliseconds.
type ClassAttack struct {
	Kind     string  `json:"kind"`
	Damage   string  `json:"damage"`
	Radius   float64 `json:"radius,omitempty"`
	Angle    float64 `json:"angle,omitempty"`
	Height   float64 `json:"height,omitempty"`
	Range    float64 `json:"range,omitempty"`
	Width    float64 `json:"width,omitempty"`
	LengthMs int64   `json:"length_ms"`
	Hit      float64 `json:"hit"`
	Cancel   float64 `json:"cancel"`
	Ready    float64 `json:"ready"`
}

// Primary is a value for each primary stat; one at 0 is left out.
type Primary struct {
	STR int `json:"str,omitempty"`
	DEX int `json:"dex,omitempty"`
	INT int `json:"int,omitempty"`
	AGI int `json:"agi,omitempty"`
	VIT int `json:"vit,omitempty"`
}

// ClassChain is a root skill and the follow-ups its key offers in order.
type ClassChain struct {
	Root   string          `json:"root"`
	Follow []ClassFollowUp `json:"follow"`
}

// ClassFollowUp is a skill a root's key offers while its condition holds.
type ClassFollowUp struct {
	Skill string         `json:"skill"`
	When  ClassCondition `json:"when"`
}

// ClassCondition is a follow-up's one condition; the others read null, durations in milliseconds.
type ClassCondition struct {
	AfterMs        *int64   `json:"after_ms" tstype:"number | null"`
	Controlled     []string `json:"controlled" tstype:"string[] | null"`
	Far            *float64 `json:"far" tstype:"number | null"`
	DodgedMs       *int64   `json:"dodged_ms" tstype:"number | null"`
	BlockedMs      *int64   `json:"blocked_ms" tstype:"number | null"`
	ControlledSelf bool     `json:"controlled_self"`
}

// ClassesOf is the classes' view, in file order.
func ClassesOf(d *gamedata.Data) []Class {
	out := make([]Class, 0, len(d.Classes()))
	for _, c := range d.Classes() {
		cl := Class{
			ID:          string(c.ID),
			Name:        c.Name,
			Description: c.Description,
			Weapon:      string(c.Weapon),
			Look:        ClassLook{Model: c.Look.Model, Tint: c.Look.Tint},
			Attack:      attackOf(c.Attack),
			BaseStats:   primaryOf(c.BaseStats),
			AutoAssign:  primaryOf(c.AutoAssign),
			Skills:      c.Skills,
			Chains:      chainsOf(c.Chains),
		}
		if c.Parent != "" {
			parent := string(c.Parent)
			cl.Parent = &parent
		}
		if cl.Skills == nil {
			cl.Skills = []string{}
		}
		out = append(out, cl)
	}
	return out
}

func attackOf(a gamedata.Attack) ClassAttack {
	return ClassAttack{
		Kind:     string(a.Shape.Kind),
		Damage:   string(a.Damage),
		Radius:   a.Shape.Radius,
		Angle:    a.Shape.Angle,
		Height:   a.Shape.Height,
		Range:    a.Shape.Range,
		Width:    a.Shape.Width,
		LengthMs: a.Length.Milliseconds(),
		Hit:      a.Hit,
		Cancel:   a.Cancel,
		Ready:    a.Ready,
	}
}

// primaryOf is nil for stats that name none.
func primaryOf(s gamedata.Stats) *Primary {
	if s == (gamedata.Stats{}) {
		return nil
	}
	return &Primary{STR: s.STR, DEX: s.DEX, INT: s.INT, AGI: s.AGI, VIT: s.VIT}
}

func chainsOf(chains []gamedata.Chain) []ClassChain {
	out := make([]ClassChain, 0, len(chains))
	for _, ch := range chains {
		c := ClassChain{Root: ch.Root, Follow: make([]ClassFollowUp, 0, len(ch.Follow))}
		for _, f := range ch.Follow {
			c.Follow = append(c.Follow, ClassFollowUp{Skill: f.Skill, When: conditionOf(f.When)})
		}
		out = append(out, c)
	}
	return out
}

func conditionOf(w gamedata.ChainCondition) ClassCondition {
	out := ClassCondition{Controlled: w.Controlled, ControlledSelf: w.ControlledSelf}
	if w.After > 0 {
		ms := w.After.Milliseconds()
		out.AfterMs = &ms
	}
	if w.Far > 0 {
		out.Far = &w.Far
	}
	if w.Dodged > 0 {
		ms := w.Dodged.Milliseconds()
		out.DodgedMs = &ms
	}
	if w.Blocked > 0 {
		ms := w.Blocked.Milliseconds()
		out.BlockedMs = &ms
	}
	return out
}

package worldtest

import (
	"finga/internal/application/world/instance"
	model "finga/internal/model/world"
)

// Echo is the Push a test map is built with: each event goes out as itself, so a Sink holds the model's events and a test reads them by their type.
type Echo struct{}

var _ instance.Push = Echo{}

// Damage is the event itself.
func (Echo) Damage(d model.Damage) any { return d }

// AreaEntered is the event itself.
func (Echo) AreaEntered(e model.AreaEntered) any { return e }

// AttackUsed is the event itself.
func (Echo) AttackUsed(e model.AttackUsed) any { return e }

// SkillUsed is the event itself.
func (Echo) SkillUsed(e model.SkillUsed) any { return e }

// MobAttacked is the event itself.
func (Echo) MobAttacked(e model.MobAttacked) any { return e }

// Died is the event itself.
func (Echo) Died(e model.Died) any { return e }

// Respawned is the event itself.
func (Echo) Respawned(e model.Respawned) any { return e }

// ExpGained is the event itself.
func (Echo) ExpGained(e model.ExpGained) any { return e }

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

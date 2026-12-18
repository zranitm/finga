package instance

import model "finga/internal/model/world"

// echo is the Push of a test map built by hand: each event goes out as itself.
type echo struct{}

func (echo) Damage(d model.Damage) any           { return d }
func (echo) AreaEntered(e model.AreaEntered) any { return e }

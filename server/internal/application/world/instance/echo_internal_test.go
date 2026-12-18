package instance

import model "finga/internal/model/world"

// echo is the Push of a test map built by hand: each event goes out as itself.
type echo struct{}

func (echo) Damage(d model.Damage) any           { return d }
func (echo) AreaEntered(e model.AreaEntered) any { return e }
func (echo) AttackUsed(e model.AttackUsed) any   { return e }
func (echo) SkillUsed(e model.SkillUsed) any     { return e }
func (echo) MobAttacked(e model.MobAttacked) any { return e }
func (echo) Died(e model.Died) any               { return e }
func (echo) Respawned(e model.Respawned) any     { return e }
func (echo) ExpGained(e model.ExpGained) any     { return e }

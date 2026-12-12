package instance

import (
	"slices"

	model "finga/internal/model/world"
)

// A field of a player's view travels one of two ways: a step can say it changed (and the client reads it back against its
// last view of the body), or only a whole view can. playerFields is every such field, once: the comparisons that decide
// between a step and a whole view, and the step itself, are built from it, so a field added to the view is a row here
// (TestEveryFieldOfAViewIsInTheTable fails until it is) and not an edit of four lists.
type playerField struct {
	covers string                                               // the PlayerView field it carries, as reflection names it; "State.X" for a field of the state
	same   func(a, b *model.PlayerView) bool                    // whether a and b agree in it
	step   func(st *model.PlayerStep, v, was *model.PlayerView) // sets it on a step; nil for a field only a whole view carries
	own    bool                                                 // a field only the player's own reconcile reads: it goes in OwnState, in no view others hold
}

// quantizedFields are the fields of the view's state a step carries as whole units, from the baseline kept in sentPlayer.
var quantizedFields = []string{
	"State.X", "State.Y", "State.Z", "State.VX", "State.VY", "State.VZ", "State.HX", "State.HZ",
}

var playerFields = []playerField{
	{covers: "ID", same: func(a, b *model.PlayerView) bool { return a.ID == b.ID }},
	{covers: "Slot", same: func(a, b *model.PlayerView) bool { return a.Slot == b.Slot }},
	{covers: "Name", same: func(a, b *model.PlayerView) bool { return a.Name == b.Name }},
	{covers: "Class", same: func(a, b *model.PlayerView) bool { return a.Class == b.Class }},
	{covers: "Level", same: func(a, b *model.PlayerView) bool { return a.Level == b.Level }},
	{covers: "MaxHP", same: func(a, b *model.PlayerView) bool { return a.MaxHP == b.MaxHP }},
	{covers: "Dead", same: func(a, b *model.PlayerView) bool { return a.Dead == b.Dead }},
	{covers: "Invulnerable", same: func(a, b *model.PlayerView) bool { return a.Invulnerable == b.Invulnerable }},
	{covers: "Dodging", same: func(a, b *model.PlayerView) bool { return a.Dodging == b.Dodging }},
	{covers: "Shield", same: func(a, b *model.PlayerView) bool { return a.Shield == b.Shield }},
	{covers: "Team", same: func(a, b *model.PlayerView) bool { return a.Team == b.Team }},
	{covers: "Bot", same: func(a, b *model.PlayerView) bool { return a.Bot == b.Bot }},
	{covers: "Look", same: func(a, b *model.PlayerView) bool { return a.Look == b.Look }},
	{
		covers: "WeaponEnhancement",
		same:   func(a, b *model.PlayerView) bool { return a.WeaponEnhancement == b.WeaponEnhancement },
	},
	{covers: "State.Move", own: true, same: func(a, b *model.PlayerView) bool { return a.State.Move == b.State.Move }},
	{covers: "State.Slow", own: true, same: func(a, b *model.PlayerView) bool { return a.State.Slow == b.State.Slow }},
	{covers: "State.Walk", own: true, same: func(a, b *model.PlayerView) bool { return a.State.Walk == b.State.Walk }},
	{
		covers: "State.Beats",
		own:    true,
		same:   func(a, b *model.PlayerView) bool { return a.State.Beats == b.State.Beats },
	},
	{
		covers: "State.Ceiling",
		own:    true,
		same:   func(a, b *model.PlayerView) bool { return a.State.Ceiling == b.State.Ceiling },
	},
	{
		covers: "State.Jumped",
		own:    true,
		same:   func(a, b *model.PlayerView) bool { return a.State.Jumped == b.State.Jumped },
	},
	{
		covers: "State.Pressed",
		own:    true,
		same:   func(a, b *model.PlayerView) bool { return a.State.Pressed == b.State.Pressed },
	},
	{covers: "State.Plunging", same: func(a, b *model.PlayerView) bool { return a.State.Plunging == b.State.Plunging }},
	{covers: "Statuses", same: func(a, b *model.PlayerView) bool { return slices.Equal(a.Statuses, b.Statuses) }},
	{
		covers: "HP",
		same:   func(a, b *model.PlayerView) bool { return a.HP == b.HP },
		step: func(st *model.PlayerStep, v, was *model.PlayerView) {
			if v.HP != was.HP {
				st.HP = new(int32(v.HP)) //nolint:gosec // HP is a few thousand
			}
		},
	},
	{
		covers: "Aim",
		same:   func(a, b *model.PlayerView) bool { return a.Aim == b.Aim },
		step: func(st *model.PlayerStep, v, was *model.PlayerView) {
			if v.Aim != was.Aim {
				st.Aim = new(v.Aim)
			}
		},
	},
	{
		covers: "State.OnGround",
		same:   func(a, b *model.PlayerView) bool { return a.State.OnGround == b.State.OnGround },
		step: func(st *model.PlayerStep, v, was *model.PlayerView) {
			if v.State.OnGround != was.State.OnGround {
				st.OnGround = new(v.State.OnGround)
			}
		},
	},
	{
		covers: "State.Sprint",
		same:   func(a, b *model.PlayerView) bool { return a.State.Sprint == b.State.Sprint },
		step: func(st *model.PlayerStep, v, was *model.PlayerView) {
			if v.State.Sprint != was.State.Sprint {
				st.Sprint = new(
					int32(v.State.Sprint),
				) //nolint:gosec // a sprint's count stops at its start, a few hundred sub-steps
			}
		},
	},
	{covers: "State.Held", own: true, same: func(a, b *model.PlayerView) bool { return a.State.Held == b.State.Held }},
	{
		covers: "State.Flying",
		same:   func(a, b *model.PlayerView) bool { return a.State.Flying == b.State.Flying },
		step: func(st *model.PlayerStep, v, was *model.PlayerView) {
			if v.State.Flying != was.State.Flying {
				st.Flying = new(v.State.Flying)
			}
		},
	},
	{
		covers: "State.Climb", // whether it holds a climb: the rest of the hold is the player's own, sent whole
		same:   func(a, b *model.PlayerView) bool { return (a.State.Climb.Kind != 0) == (b.State.Climb.Kind != 0) },
		step: func(st *model.PlayerStep, v, was *model.PlayerView) {
			if (v.State.Climb.Kind != 0) != (was.State.Climb.Kind != 0) {
				st.Climbing = new(v.State.Climb.Kind != 0)
			}
		},
	},
}

// sameButMotion is whether a and b differ in nothing a step can say: what only a whole view carries is the same in both.
func sameButMotion(a, b *model.PlayerView) bool {
	for _, f := range playerFields {
		if !f.own && f.step == nil && !f.same(a, b) {
			return false
		}
	}
	return true
}

// motionOnly is whether a and b differ in at most where the player is and what a step says: a step that says nothing
// else may wait for its tick.
func motionOnly(a, b *model.PlayerView) bool {
	for _, f := range playerFields {
		if !f.own && f.step != nil && !f.same(a, b) {
			return false
		}
	}
	return true
}

// stepFields sets on st what a step says of v against was.
func stepFields(st *model.PlayerStep, v, was *model.PlayerView) {
	for _, f := range playerFields {
		if f.step != nil {
			f.step(st, v, was)
		}
	}
}

// mobField is playerField for a mob's view.
type mobField struct {
	covers string
	same   func(a, b *model.MobView) bool
	step   func(st *model.MobStep, v, was *model.MobView)
}

// quantizedMobFields are the fields of a mob's view a step carries as whole units.
var quantizedMobFields = []string{"X", "Y", "Z", "Yaw"}

var mobFields = []mobField{
	{covers: "ID", same: func(a, b *model.MobView) bool { return a.ID == b.ID }},
	{covers: "Type", same: func(a, b *model.MobView) bool { return a.Type == b.Type }},
	{covers: "MaxHP", same: func(a, b *model.MobView) bool { return a.MaxHP == b.MaxHP }},
	{covers: "Evading", same: func(a, b *model.MobView) bool { return a.Evading == b.Evading }},
	{covers: "Statuses", same: func(a, b *model.MobView) bool { return slices.Equal(a.Statuses, b.Statuses) }},
	{
		covers: "HP",
		same:   func(a, b *model.MobView) bool { return a.HP == b.HP },
		step: func(st *model.MobStep, v, was *model.MobView) {
			if v.HP != was.HP {
				st.HP = new(int32(v.HP)) //nolint:gosec // HP is a few thousand
			}
		},
	},
	{
		covers: "Pose",
		same:   func(a, b *model.MobView) bool { return a.Pose == b.Pose },
		step: func(st *model.MobStep, v, was *model.MobView) {
			if v.Pose != was.Pose {
				st.Pose = new(v.Pose)
			}
		},
	},
}

func sameMobButMotion(a, b *model.MobView) bool {
	for _, f := range mobFields {
		if f.step == nil && !f.same(a, b) {
			return false
		}
	}
	return true
}

func sameMobMotion(a, b *model.MobView) bool {
	for _, f := range mobFields {
		if f.step != nil && !f.same(a, b) {
			return false
		}
	}
	return true
}

func stepMobFields(st *model.MobStep, v, was *model.MobView) {
	for _, f := range mobFields {
		if f.step != nil {
			f.step(st, v, was)
		}
	}
}

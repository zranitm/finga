package instance

import (
	"reflect"
	"slices"
	"testing"

	model "finga/internal/model/world"
	"finga/internal/shared/sim"
)

// fieldsOf are the names of a struct's fields, those of a nested struct named State prefixed with it.
func fieldsOf(t reflect.Type) []string {
	var out []string
	for f := range t.Fields() {
		if f.Name == "State" {
			for g := range f.Type.Fields() {
				out = append(out, "State."+g.Name)
			}
			continue
		}
		out = append(out, f.Name)
	}
	return out
}

// Every field of a player's view is in the table, or is one a step carries in whole units: a field added to the view
// and not to the table would go out in no step and make no view whole, and a watcher would never hear of its change.
func TestEveryFieldOfAViewIsInTheTable(t *testing.T) {
	var covered []string
	for _, f := range playerFields {
		covered = append(covered, f.covers)
	}
	covered = append(covered, quantizedFields...)
	for _, name := range fieldsOf(reflect.TypeFor[model.PlayerView]()) {
		if !slices.Contains(covered, name) {
			t.Errorf(
				"PlayerView.%s is in no row of playerFields: add one, as a field a step says or only a whole view",
				name,
			)
		}
	}
	for _, name := range covered {
		if !slices.Contains(fieldsOf(reflect.TypeFor[model.PlayerView]()), name) {
			t.Errorf("a row of playerFields covers %s, which the view doesn't have", name)
		}
	}
}

// The same for a mob's view.
func TestEveryFieldOfAMobViewIsInTheTable(t *testing.T) {
	var covered []string
	for _, f := range mobFields {
		covered = append(covered, f.covers)
	}
	covered = append(covered, quantizedMobFields...)
	for _, name := range fieldsOf(reflect.TypeFor[model.MobView]()) {
		if !slices.Contains(covered, name) {
			t.Errorf("MobView.%s is in no row of mobFields: add one, as a field a step says or only a whole view", name)
		}
	}
	for _, name := range covered {
		if !slices.Contains(fieldsOf(reflect.TypeFor[model.MobView]()), name) {
			t.Errorf("a row of mobFields covers %s, which the view doesn't have", name)
		}
	}
}

// A view whose weapon's enhancement changed is sent whole: a step can't say it, and the glow others see follows it.
func TestAnEnhancedWeaponMakesTheViewWhole(t *testing.T) {
	was := model.PlayerView{WeaponEnhancement: 3}
	now := was
	now.WeaponEnhancement = 4
	if sameButMotion(&now, &was) {
		t.Fatal("a weapon enhanced from 3 to 4 left the view a candidate for a step, which can't carry it")
	}
}

// A change in the state only the player's own reconcile reads isn't a change others hold: it sends neither a whole view nor a step.
func TestAChangeInOwnStateLeavesOthersViewsAsTheyAre(t *testing.T) {
	was := model.PlayerView{}
	now := was
	now.State.Held, now.State.Walk, now.State.Beats = 30, true, 2
	now.State.Move = sim.Move{VX: -13, Left: 9}
	if !sameButMotion(&now, &was) || !motionOnly(&now, &was) {
		t.Fatal("a change in the own state alone made the view one others must be sent again")
	}
}

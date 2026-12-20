package online

import (
	"reflect"
	"testing"

	"finga/internal/application/world"
	"finga/internal/infra/push"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
)

// What the world's join found reaches the Welcome whole: the player, its map and tick rate, the waypoints found and the world's view of the character.
func TestAWelcomeKeepsWhatTheJoinFound(t *testing.T) {
	id := kernel.NewCharacterID()
	view := world.View{
		ID: id, Name: "Ayla", Class: "warrior", Level: 7, HP: 90, MaxHP: 120,
		MapID: "town", TickRateHz: 30, JoinSeq: 4, Waypoints: []string{"a", "b"},
	}
	var w push.WelcomeParts
	if err := joinedSection(t.Context(), id, view, &w); err != nil {
		t.Fatal(err)
	}
	wantPlayer := model.Player{ID: id, Name: "Ayla", Class: "warrior", Level: 7, HP: 90, MaxHP: 120}
	if w.Player != wantPlayer || w.MapID != "town" || w.TickRateHz != 30 ||
		!reflect.DeepEqual(w.Waypoints, []string{"a", "b"}) ||
		!reflect.DeepEqual(w.World, view) ||
		w.ServerTime.IsZero() {
		t.Fatalf("the Welcome is %+v, want the join's player, map, tick rate, waypoints and view", w)
	}
}

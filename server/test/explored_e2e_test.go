package e2e_test

import (
	"context"
	"testing"
	"time"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/shared/explore"
	"finga/internal/shared/gamedata"
	"finga/test/e2etest"
)

// dungeon-maps.md section 6: a player enters Greyfang Cave and hears what they've uncovered of it, once; walks to the bats' camp in the hall, hearing nothing more; leaves and comes back, and the second visit opens with what the first uncovered and more (the ground they walked to is in it), judged by what the world sends. A region never keeps a map.
func TestWhatAPlayerUncoversOfADungeonIsThereOnTheNextVisit(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	token, id := s.CreateCharacter(t, "delver", "Delver", "warrior")
	spots := e2etest.Spots(t)
	s.Place(
		t,
		id,
		"willowmere",
		gamedata.Point{X: spots.CaveGate.X - 2, Z: spots.CaveGate.Z},
		400,
		0,
	) // by the cave's gate: the walk there isn't what's tested
	data, err := s.GameData()
	if err != nil {
		t.Fatal(err)
	}
	cave, ok := data.Map("greyfang_cave")
	if !ok || cave.Explore == nil {
		t.Fatal("Greyfang Cave has no exploration grid")
	}
	w, h := cave.Explore.Rock.W(), cave.Explore.Rock.H()
	l, _ := s.Hello(t, token, id)

	l.Hop(t, spots.CaveGate, "greyfang_cave", spots.CaveMouth)
	first := l.Expect("Explored")
	cx, cz := explore.CellOf(spots.CaveMouth.X, spots.CaveMouth.Z)
	opening, err := explore.Decode(first.Data.(*clientv1.Explored).GetCells(), w, h)
	if err != nil {
		t.Fatal(err)
	}
	if !opening.Has(cx, cz) || len(l.Explored) != 1 {
		t.Fatalf("the first visit's %d Explored; want the gate's own cell uncovered", len(l.Explored))
	}
	camp := gamedata.Point{X: spots.FarBats.X, Z: spots.FarBats.Z}
	bx, bz := explore.CellOf(camp.X, camp.Z)
	if opening.Has(bx, bz) {
		t.Fatal("the bats' camp was uncovered before the walk there")
	}
	if !l.WalkTo(camp, 60*time.Second) {
		t.Fatalf("could not walk to the bats' camp (at %.1f, %.1f)", l.X, l.Z)
	}
	if len(l.Explored) != 1 {
		t.Fatalf("%d Explored heard by the end of the walk; want nothing more while walking", len(l.Explored))
	}

	l.Hop(t, spots.CaveMouth, "willowmere", spots.CaveGate)
	l.Hop(t, spots.CaveGate, "greyfang_cave", spots.CaveMouth)
	second := l.Expect("Explored")
	again, err := explore.Decode(second.Data.(*clientv1.Explored).GetCells(), w, h)
	if err != nil {
		t.Fatal(err)
	}
	if !again.Has(bx, bz) || again.Count() <= opening.Count() {
		t.Fatalf(
			"the second visit opens with %d cells, the first with %d, the camp's %v; want it to hold the walk",
			again.Count(),
			opening.Count(),
			again.Has(bx, bz),
		)
	}
	for z := range h {
		for x := range w {
			if opening.Has(x, z) && !again.Has(x, z) {
				t.Fatalf("cell (%d, %d) was uncovered on the first visit and is dark on the second", x, z)
			}
		}
	}
	var rows int
	if err := s.DB.QueryRow(context.Background(), `SELECT count(*) FROM explored WHERE character_id = $1 AND place_id = 'willowmere'`, id).
		Scan(&rows); err != nil ||
		rows != 0 {
		t.Fatalf("%d explored rows for a region (%v); want none", rows, err)
	}
}

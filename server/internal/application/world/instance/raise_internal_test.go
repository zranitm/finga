package instance

import (
	"testing"

	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	model "finga/internal/model/world"
)

// Each place a message is raised for is the cells of the ends it names: a mob's attack the cell of the mob and the cell its blow lands in, a swing its player's alone, and what names none, anywhere.
func TestARaisedMessageIsHeardWhereItsCallNamed(t *testing.T) {
	n := newInterest(gamedata.Interest{Cell: 10, Behind: 1, Ahead: 1, Side: 1}, 100, 100)
	player := kernel.NewCharacterID()
	n.where[mobOf(1)] = n.of(15, 5)
	n.where[playerOf(player)] = n.of(75, 85)
	i := &Instance{
		interest: n,
		events: []any{
			raised{heard: heardAtSourceAndPoint, src: model.EntityRef{Mob: 1}, to: [2]float64{55, 25}},
			raised{heard: heardAtSource, src: model.EntityRef{Player: player}},
			raised{heard: heardAtEnds, src: model.EntityRef{Mob: 1}, tgt: model.EntityRef{Player: player}},
			raised{},
			"an event not yet raised through a call",
		},
	}
	want := []place{
		{source: n.of(15, 5), target: n.of(55, 25)},
		{source: n.of(75, 85), target: -1},
		{source: n.of(15, 5), target: n.of(75, 85)},
		{anywhere: true},
		{anywhere: true},
	}
	for k, got := range i.heard() {
		if got != want[k] {
			t.Errorf("event %d is heard at %+v, want %+v", k, got, want[k])
		}
	}
}

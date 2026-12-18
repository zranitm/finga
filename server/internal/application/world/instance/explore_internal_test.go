package instance

import (
	"testing"
	"time"

	"finga/internal/model/explore"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/sim"
	model "finga/internal/model/world"
)

// puts records the checkpoints an instance saves.
type puts struct{ got []model.Checkpoint }

func (p *puts) Put(cp model.Checkpoint) { p.got = append(p.got, cp) }

// openPlace is an instance over a place of open ground 2600 by 20 m, one player in it on a 20 Hz clock, who walks 2 m a tick east, into a new cell each time.
func openPlace(t *testing.T) (*Instance, *player, *puts) {
	t.Helper()
	rock := explore.New(1300, 10)
	reach := explore.New(1300, 10)
	for z := range 10 {
		for x := range 1300 {
			reach.Set(x, z)
		}
	}
	saves := &puts{}
	p := &player{state: sim.State{X: 1, Z: 10, OnGround: true}}
	p.ID = kernel.NewCharacterID()
	i := &Instance{
		deps: Services{Push: echo{}},
		m: &gamedata.Map{
			ID: "hollow",
		},
		exploration: &exploration{place: &explore.Place{Rock: rock, Reachable: reach, Total: 1000}},
		tuning:      Tuning{TickInterval: 50 * time.Millisecond, CheckpointInterval: 30 * time.Second},
		saves:       saves,
		players:     map[kernel.CharacterID]*player{p.ID: p},
		order:       []kernel.CharacterID{p.ID},
	}
	i.startExploring(p)
	saves.got = nil
	return i, p, saves
}

// The queue of a changed map is paced by its player's changes and by the clock, not the other way round: however far they walk, the map is put at most once every ten seconds, and the first change is put at once.
func TestAChangingMapIsPutAtMostEveryTenSeconds(t *testing.T) {
	i, p, saves := openPlace(t)
	ticks := int(60 * time.Second / i.tuning.TickInterval) // a minute of walking, a new cell every tick
	for range ticks {
		i.tick++
		p.state.X += 2
		i.exploration.step(i)
	}
	if p.explore.count < 100 {
		t.Fatalf("explored %d cells; the walk should have uncovered far more", p.explore.count)
	}
	n := len(saves.got)
	if n < 5 || n > 7 {
		t.Fatalf("%d puts in a minute of walking; want one every ten seconds, six", n)
	}
	for _, cp := range saves.got {
		if cp.Explored == nil || cp.Explored.Place != "hollow" {
			t.Fatalf("a put carried %+v; want the place's map", cp.Explored)
		}
	}
}

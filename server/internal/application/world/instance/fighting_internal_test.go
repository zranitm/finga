package instance

import (
	"testing"

	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	model "finga/internal/model/world"
)

// A hit wound up when a round or a match ended is dropped, and does not land after it, in Between or in the next round: outside a match's fight no blow lands. In the fight it does.
func TestAWindUpLandsOnlyInTheFight(t *testing.T) {
	for _, tc := range []struct {
		phase model.MatchPhase
		lands bool
	}{
		{model.PhaseFight, true},
		{model.PhaseBetween, false},
		{model.PhaseResult, false},
		{model.PhaseCountdown, false},
	} {
		p := &player{}
		p.ID = kernel.NewCharacterID()
		landed := 0
		p.windUps = []windUp{{at: 5, land: func() { landed++ }}}
		i := &Instance{
			tick:    5,
			players: map[kernel.CharacterID]*player{p.ID: p},
			order:   []kernel.CharacterID{p.ID},
			match:   &match{phase: tc.phase},
		}
		i.landWindUps()
		i.match.phase = model.PhaseFight // the next round
		i.tick++
		i.landWindUps()
		if (landed > 0) != tc.lands {
			t.Errorf(
				"a wind-up due in phase %v: landed %d times, want it %v",
				tc.phase,
				landed,
				map[bool]string{true: "landed in the fight", false: "dropped"}[tc.lands],
			)
		}
	}
}

// A poison that outlasts a round does no harm in Between or after the match: damage over time runs only in the fight.
func TestDamageOverTimeHurtsOnlyInTheFight(t *testing.T) {
	for _, tc := range []struct {
		name  string
		match *match
		hurt  bool
	}{
		{"on a map with no match", nil, true},
		{"in the fight", &match{phase: model.PhaseFight, fighters: map[kernel.CharacterID]*fighter{}}, true},
		{"between rounds", &match{phase: model.PhaseBetween}, false},
		{"in the result", &match{phase: model.PhaseResult}, false},
	} {
		p := &player{}
		p.ID, p.HP = kernel.NewCharacterID(), 100
		p.statuses.Inflict(
			model.Infliction{Status: gamedata.Status{ID: "poison", Group: gamedata.Dot}, Ticks: 100, Every: 1},
			1,
			0,
			0,
			0,
		)
		i := &Instance{
			tick:    3,
			m:       &gamedata.Map{},
			players: map[kernel.CharacterID]*player{p.ID: p},
			order:   []kernel.CharacterID{p.ID},
			match:   tc.match,
			deps:    Services{Push: echo{}},
		}
		i.runStatuses()
		if hurt := len(i.events) > 0; hurt != tc.hurt {
			t.Errorf("%s: %d damage events, want them only in the fight", tc.name, len(i.events))
		}
	}
}

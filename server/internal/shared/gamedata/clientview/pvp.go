package clientview

import (
	"maps"
	"slices"

	"finga/internal/shared/gamedata"
)

// Pvp is the client's share of the PvP rules: each mode the queue takes, the count into a round, a battle's goal, length and respawn, the kit's level and the placement matches a rating takes before it shows.
type Pvp struct {
	Modes       []PvpMode `json:"modes"`
	CountdownMs int64     `json:"countdown_ms"`
	Battle      PvpBattle `json:"battle"`
	KitLevel    int       `json:"kit_level"`
	Placement   int       `json:"placement"`
}

// PvpMode is a mode's name, side size, whether it is rated, its map and the rounds a match is best of, none for a battle.
type PvpMode struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Team   int    `json:"team"`
	Rated  bool   `json:"rated"`
	Map    string `json:"map"`
	BestOf *int   `json:"best_of" tstype:"number | null"`
}

// PvpBattle is a battle's goal, length and respawn.
type PvpBattle struct {
	Goal      int   `json:"goal"`
	LengthMs  int64 `json:"length_ms"`
	RespawnMs int64 `json:"respawn_ms"`
}

// PvpOf is the PvP view.
func PvpOf(d *gamedata.Data) Pvp {
	p := d.Pvp()
	out := Pvp{
		Modes:       make([]PvpMode, 0, len(p.Modes)),
		CountdownMs: p.Rounds.Countdown.Milliseconds(),
		Battle: PvpBattle{
			Goal:      p.Battle.Goal,
			LengthMs:  p.Battle.Length.Milliseconds(),
			RespawnMs: p.Battle.Respawn.Milliseconds(),
		},
		Placement: p.Rating.Placement,
	}
	if classes := slices.Sorted(maps.Keys(p.Kits)); len(classes) > 0 { // every class's kit is at the one level
		out.KitLevel = p.Kits[classes[0]].Level
	}
	for _, m := range p.Modes {
		mode := PvpMode{ID: m.ID, Name: m.Name, Team: m.Team, Rated: m.Rated, Map: m.Map}
		if !m.Battle() {
			mode.BestOf = &m.Rounds.BestOf
		}
		out.Modes = append(out.Modes, mode)
	}
	return out
}

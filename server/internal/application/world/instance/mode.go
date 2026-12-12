package instance

import (
	"math"

	model "finga/internal/model/world"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
)

// feature is something a map may let a player do.
type feature uint8

const (
	canPortal  feature = iota // take a portal to another map
	canTrade                  // trade with another player
	canExplore                // uncover a place below
	canFly                    // fly and climb
	canChange                 // change items, gear, points, traits, or teleport
)

// mode is what makes a map a world map or a match's arena: the questions the map's code asks of it.
// A world map's answers are the plain ones, so its code never names a match.
type mode interface {
	// fighting is whether players may attack and use skills now.
	fighting() bool
	// pvp is whether players fight each other.
	pvp() bool
	// side is the player's side, 1 or 2; 0 where players have none.
	side(id kernel.CharacterID) int
	// allows is whether the map lets players do f.
	allows(f feature) bool
	// kit is a player's derived stats as the map has them.
	kit(class kernel.Class, d progression.Derived) progression.Derived
	// holdsUntil is the tick up to which every player is held in place, 0 for none.
	holdsUntil() uint64
}

// mode is the map's: its match, or the world map's plain one.
func (i *Instance) mode() mode {
	if i.match != nil {
		return i.match
	}
	return worldMode{}
}

// worldMode is a world map: players fight mobs, any time, and do everything.
type worldMode struct{}

func (worldMode) fighting() bool                                                { return true }
func (worldMode) pvp() bool                                                     { return false }
func (worldMode) side(kernel.CharacterID) int                                   { return 0 }
func (worldMode) allows(feature) bool                                           { return true }
func (worldMode) kit(_ kernel.Class, d progression.Derived) progression.Derived { return d }
func (worldMode) holdsUntil() uint64                                            { return 0 }

var (
	_ mode = worldMode{}
	_ mode = (*match)(nil)
)

// fighting is whether the match lets its fighters attack and use skills: in a round or a battle's fight, not before or after.
func (m *match) fighting() bool { return m.phase == model.PhaseFight }

func (m *match) pvp() bool { return true }

// side is the player's side in the match, 1 or 2; 0 for one who isn't a fighter.
func (m *match) side(id kernel.CharacterID) int {
	if f, ok := m.fighters[id]; ok {
		return f.side + 1
	}
	return 0
}

// allows is false of everything a match leaves out: its map has no portals, trading, exploring, wings or changes of kit.
func (m *match) allows(feature) bool { return false }

// kit is the class's HP scaled by the mode's and the class's factors, and no regen.
func (m *match) kit(class kernel.Class, d progression.Derived) progression.Derived {
	d.MaxHP = int(math.Round(float64(d.MaxHP) * m.rules.Scale.HP * m.rules.Kits[class].HP))
	d.HPRegen = 0
	return d
}

// holdsUntil is the end of the countdown, while one runs.
func (m *match) holdsUntil() uint64 {
	if m.phase == model.PhaseCountdown {
		return m.ends
	}
	return 0
}

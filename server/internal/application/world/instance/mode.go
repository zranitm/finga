package instance

import (
	"math"

	"finga/internal/application/world/bots"
	"finga/internal/application/world/mobs"
	model "finga/internal/model/world"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
	"finga/internal/shared/sim"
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
	// strike lands p's hit s on what it reaches, the mobs on a world map or the enemy players in a match,
	// and reports whether it reached one.
	strike(i *Instance, p *player, lock model.EntityRef, s mobs.Strike) bool
	// afflict lands a status skill s the same way, with no damage.
	afflict(i *Instance, p *player, lock model.EntityRef, s mobs.Strike)
	// scaleDot is a damage over time's amount, by whom it was inflicted, as the map scales it.
	scaleDot(i *Instance, by kernel.CharacterID, amount int) int
	// regens is whether players regain HP by their own regen.
	regens() bool
	// kill is p out of HP.
	kill(i *Instance, p *player)
	// revive handles a dead player whose time has come, and reports whether it did;
	// a world map leaves them to the caller.
	revive(i *Instance, p *player) bool
	// settleDowns is what follows the tick's blows.
	settleDowns(i *Instance)
	// admit lets a join in, or answers it; false refuses it, as a match does one it doesn't have.
	admit(i *Instance, j *joinMsg) bool
	// joined is what follows a player's arrival on the map.
	joined(i *Instance, p *player)
	// away is whether id's place is held through a drop.
	away(id kernel.CharacterID) bool
	// fighterIn is id's place in the match while they're on the map before the outcome; nil otherwise.
	fighterIn(i *Instance, id kernel.CharacterID) (*player, *fighter)
	// forfeit answers a player's leaving the match, left a fighter's leaving the map some other way.
	forfeit(i *Instance, m forfeitMsg)
	left(i *Instance, id kernel.CharacterID, body *player)
	// walled is whether the prep wall stands, and geometry what p's body moves through.
	walled() bool
	geometry(i *Instance, p *player) sim.Geometry
	// botRing is the bots' memory of the match, nil for none.
	botRing() *bots.Ring
	// The match's work in a tick, in the order of Step's phases: drop the fighters whose grace ran out, run the
	// clock, have the bots decide, judge a round, run a battle, and tell the match; a world map has none.
	dropAway(i *Instance)
	begin(i *Instance)
	think(i *Instance)
	judge(i *Instance)
	runBattle(i *Instance)
	tellMatch(i *Instance)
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
func (worldMode) regens() bool                                                  { return true }
func (worldMode) holdsUntil() uint64                                            { return 0 }

func (worldMode) strike(i *Instance, p *player, _ model.EntityRef, s mobs.Strike) bool {
	return i.strikeMobs(p, s)
}

func (worldMode) afflict(i *Instance, _ *player, _ model.EntityRef, s mobs.Strike) {
	i.arena.Afflict(s)
}

func (worldMode) scaleDot(_ *Instance, _ kernel.CharacterID, amount int) int { return amount }

func (worldMode) kill(i *Instance, p *player) { i.die(p) }

func (worldMode) revive(*Instance, *player) bool { return false }

func (worldMode) settleDowns(*Instance) {}

func (worldMode) admit(*Instance, *joinMsg) bool { return true }

func (worldMode) joined(*Instance, *player) {}

func (worldMode) away(kernel.CharacterID) bool { return false }

func (worldMode) fighterIn(*Instance, kernel.CharacterID) (*player, *fighter) { return nil, nil }

func (worldMode) forfeit(_ *Instance, m forfeitMsg) { m.done <- kernel.ErrPvpNotInMatch }

func (worldMode) left(*Instance, kernel.CharacterID, *player) {}

func (worldMode) walled() bool { return false }

func (worldMode) geometry(i *Instance, _ *player) sim.Geometry { return i.m.Geometry }

func (worldMode) botRing() *bots.Ring { return nil }

func (worldMode) dropAway(*Instance)  {}
func (worldMode) begin(*Instance)     {}
func (worldMode) think(*Instance)     {}
func (worldMode) judge(*Instance)     {}
func (worldMode) runBattle(*Instance) {}
func (worldMode) tellMatch(*Instance) {}

var (
	_ mode = worldMode{}
	_ mode = (*match)(nil)
)

// fighting is whether the match lets its fighters attack and use skills:
// in a round or a battle's fight, not before or after.
func (m *match) fighting() bool { return m.phase == model.PhaseFight }

func (m *match) pvp() bool { return true }

// side is the player's side in the match, 1 or 2; 0 for one who isn't a fighter.
func (m *match) side(id kernel.CharacterID) int {
	if f, ok := m.fighters[id]; ok {
		return f.side + 1
	}
	return 0
}

// allows is false of everything a match leaves out:
// its map has no portals, trading, exploring, wings or changes of kit.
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

// regens is false: a match's fighters heal by its rules alone.
func (m *match) regens() bool { return false }

// strike lands p's hit on the enemies it reaches.
func (m *match) strike(i *Instance, p *player, lock model.EntityRef, s mobs.Strike) bool {
	return i.strikePlayers(p, lock, s)
}

// afflict lands a status skill on the enemies it reaches.
func (m *match) afflict(i *Instance, p *player, lock model.EntityRef, s mobs.Strike) {
	i.afflictPlayers(p, lock, s)
}

// scaleDot scales a damage over time as the match scales a hit, by its inflicter's kit.
func (m *match) scaleDot(i *Instance, by kernel.CharacterID, amount int) int {
	return i.scaled(by, float64(amount))
}

// kill marks p fallen: they go down once every hit of the tick has landed.
func (m *match) kill(i *Instance, p *player) { i.fall(p) }

// revive puts a player back in their base: a round's downed never get here, their time never comes.
func (m *match) revive(i *Instance, p *player) bool {
	i.backInBase(p)
	return true
}

// admit lets in a fighter the match has, and refuses one it doesn't, or has had.
func (m *match) admit(i *Instance, j *joinMsg) bool { return i.joinMatch(j) }

// joined gives a fighter its bot's brain, if it is one, and tells it the match.
func (m *match) joined(i *Instance, p *player) {
	p.bot = i.botFor(p)
	i.welcome(p)
}

// away is whether id's place is held through a drop.
func (m *match) away(id kernel.CharacterID) bool {
	f := m.fighters[id]
	return f != nil && f.away != 0
}

// fighterIn is id's place in the match while they're on its map before the outcome.
func (m *match) fighterIn(i *Instance, id kernel.CharacterID) (*player, *fighter) {
	p, ok := i.players[id]
	if !ok || m.phase == model.PhaseResult {
		return nil, nil
	}
	return p, m.fighters[id]
}

func (m *match) forfeit(i *Instance, msg forfeitMsg) { i.forfeit(msg) }

func (m *match) left(i *Instance, id kernel.CharacterID, body *player) { i.leftMatch(id, body) }

// walled is whether the prep wall stands: before a round or a battle's fight starts.
func (m *match) walled() bool { return m.phase == model.PhasePrep || m.phase == model.PhaseCountdown }

// geometry is what p's body moves through: the map's solids, with the prep wall while it stands, and in a battle's
// fight the other side's base.
func (m *match) geometry(i *Instance, p *player) sim.Geometry {
	switch {
	case m.walled():
		return i.m.Walled
	case m.battle != nil:
		return i.m.Kept[m.fighters[p.ID].side]
	}
	return i.m.Geometry
}

func (m *match) botRing() *bots.Ring { return m.ring }

func (m *match) dropAway(i *Instance)  { i.dropAway() }
func (m *match) begin(i *Instance)     { i.stepMatch() }
func (m *match) think(i *Instance)     { i.thinkBots() }
func (m *match) judge(i *Instance)     { i.judgeRound() }
func (m *match) runBattle(i *Instance) { i.stepBattle() }
func (m *match) tellMatch(i *Instance) { i.tellMatch() }

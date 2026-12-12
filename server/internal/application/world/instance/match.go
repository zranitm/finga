package instance

import (
	"context"
	"fmt"
	"slices"
	"time"

	"finga/internal/application/world/bots"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/pkg/transient"
)

// Match is what makes an instance a match's: its spec, its mode, and where its outcome goes.
type Match struct {
	Spec    model.MatchSpec
	Mode    gamedata.PvpMode
	Results Results
}

// match is a match instance's state: its phase, rounds and fighters.
type match struct {
	Match
	rules    gamedata.PvpRules
	phase    model.MatchPhase
	round    int
	wins     [2]int
	ends     uint64 // the tick the phase ends
	started  time.Time
	fighters map[kernel.CharacterID]*fighter
	order    [2][]kernel.CharacterID // each side's, in the spec's order
	winner   int                     // once decided: 1 or 2, 0 a draw
	falling  []*player               // at 0 HP this tick: down once all the tick's hits have landed
	players  bool                    // the spec has players, not bots alone
	ring     *bots.Ring              // what its bots see; nil in a match with none
	seen     []bots.Seen             // the ring's frame as it's filled
	teams    [2]*bots.Team           // what each side's bots share in a team mode; nil in 1v1
	battle   *battle                 // a battle's; nil in a round mode
	tell     bool                    // it changed this tick: an arrival, a phase, a point or the score; tellMatch sends it once
}

// fighter is a place in the match and how its fighter did.
type fighter struct {
	side  int // 0 or 1
	slot  int // the side's spot
	name  string
	class kernel.Class
	bot   *model.Bot
	// standsFor is the team fighter whose place a stand-in bot took when they left.
	standsFor kernel.CharacterID
	arrived   bool
	// next is the newest build a player was sent, put on them at the next countdown; sent and revision say which they have.
	next     *model.Build
	sent     bool
	revision int
	left     bool // logged out, dropped or forfeited before the outcome
	gone     bool // off the match's map
	downs    int
	away     uint64 // the tick a fighter whose connection dropped leaves at, their place held till then; 0 while connected
}

// The messages a match's players send besides the world's.
type (
	forfeitMsg struct {
		id   kernel.CharacterID
		conn string
		done chan error
	}
	// toMatchMsg hands a player on a world map to a match's instance.
	toMatchMsg struct {
		id      kernel.CharacterID
		matchID string // the match's instance, as the Mover finds it
		mapID   string // its map
		spot    gamedata.Spot
		done    chan error
	}
	// fightMsg asks whether a player could go into a match now.
	fightMsg struct {
		id   kernel.CharacterID
		done chan error
	}
	// buildMsg hands the match a player's arena build for its next round.
	buildMsg struct {
		id    kernel.CharacterID
		build model.Build
		done  chan error
	}
)

func (m forfeitMsg) apply(i *Instance) {
	i.mode().forfeit(i, m)
}

func (m toMatchMsg) apply(i *Instance) {
	i.goToMatch(m)
}

func (m fightMsg) apply(i *Instance) {
	i.canFight(m)
}

func (m buildMsg) apply(i *Instance) {
	i.setBuild(m)
}

func newMatch(
	m Match,
	rules gamedata.PvpRules,
	points []gamedata.CapturePoint,
	tickInterval time.Duration,
	started time.Time,
) *match {
	tick := func(d time.Duration) uint64 { return model.TicksIn(d, tickInterval) }
	mt := &match{
		Match:    m,
		rules:    rules,
		phase:    model.PhasePrep,
		round:    1,
		ends:     tick(rules.Rounds.Prep),
		started:  started,
		fighters: map[kernel.CharacterID]*fighter{},
	}
	if m.Mode.Battle() {
		mt.round, mt.ends, mt.battle = 0, tick(rules.Battle.Prep), newBattle(rules.Battle, points, tickInterval)
	}
	for s, side := range m.Spec.Sides {
		for k, f := range side {
			id := f.Character
			fr := &fighter{side: s, slot: k, bot: f.Bot}
			if f.Bot != nil {
				id, fr.name, fr.class = f.Bot.ID, f.Bot.Name, f.Bot.Class
			}
			mt.fighters[id] = fr
			mt.order[s] = append(mt.order[s], id)
			mt.players = mt.players || f.Bot == nil
			if f.Bot != nil && mt.ring == nil {
				mt.ring = bots.NewRing(tick(gamedata.BotMemory))
			}
		}
	}
	if m.Mode.Team > 1 {
		mt.teams = [2]*bots.Team{{}, {}}
	}
	return mt
}

// Forfeit takes the player out of their match back to where they came from; outside one it's ErrNotInMatch.
func (i *Instance) Forfeit(ctx context.Context, id kernel.CharacterID, conn string) error {
	m := forfeitMsg{id: id, conn: conn, done: make(chan error, 1)}
	return i.ask(ctx, m, m.done)
}

// ToMatch hands the player to a match's instance at a spot on its map, once nothing in flight keeps them here.
func (i *Instance) ToMatch(
	ctx context.Context,
	id kernel.CharacterID,
	matchID, mapID string,
	spot gamedata.Spot,
) error {
	m := toMatchMsg{id: id, matchID: matchID, mapID: mapID, spot: spot, done: make(chan error, 1)}
	return i.ask(ctx, m, m.done)
}

// CanFight is nil when the player could go into a match now: on this map, alive, and on no match's.
func (i *Instance) CanFight(ctx context.Context, id kernel.CharacterID) error {
	m := fightMsg{id: id, done: make(chan error, 1)}
	return i.ask(ctx, m, m.done)
}

// SetBuild hands the match a player's arena build, which they fight with from its next round's countdown, or in a battle from its fight or their next respawn; one older than a revision it has changes nothing, nor one of a player it doesn't have.
func (i *Instance) SetBuild(ctx context.Context, id kernel.CharacterID, b model.Build) error {
	m := buildMsg{id: id, build: b, done: make(chan error, 1)}
	return i.ask(ctx, m, m.done)
}

// IsMatch reports whether the instance runs a match.
func (i *Instance) IsMatch() bool { return i.mode().pvp() }

// canFight answers a fightMsg.
func (i *Instance) canFight(m fightMsg) {
	p, ok := i.players[m.id]
	switch {
	case i.mode().pvp():
		m.done <- kernel.ErrPvpInMatch
	case !ok:
		m.done <- fmt.Errorf("%w: the character is not on this map", transient.ErrUnavailable)
	case p.class.Parent == "":
		m.done <- kernel.ErrPvpNotPromoted
	case p.dead:
		m.done <- kernel.ErrCharacterDead
	default:
		m.done <- nil
	}
}

// goToMatch hands the player to the match, keeping who they are here as their return point; the match counts one who can't go as gone.
func (i *Instance) goToMatch(m toMatchMsg) {
	p, ok := i.players[m.id]
	switch {
	case i.mode().pvp():
		m.done <- kernel.ErrPvpInMatch
		return
	case !ok:
		m.done <- fmt.Errorf("%w: the character is not on this map", transient.ErrUnavailable)
		return
	case p.dead:
		m.done <- kernel.ErrCharacterDead
		return
	case p.toMatch != nil:
		m.done <- kernel.ErrPvpInMatch // the first match keeps them
		return
	case p.itemCalls > 0:
		p.toMatch = &m // it goes once the call settles
		return
	}
	i.cancelTeleport(p, model.TeleportMoved)
	target, _ := i.data.Map(m.mapID)
	back := model.Return{MapID: i.m.ID, Channel: i.channel, Player: p.Player}
	back.Player.X, back.Player.Y, back.Player.Z, back.Player.Yaw = p.state.X, p.state.Y, p.state.Z, facing(p.state)
	back.Player.Timers = i.timersOf(p, i.now)
	back.Player.Quests = p.Quests.Clone()
	moved := back.Player
	moved.Back = &back
	i.leave(p, target, m.spot.At.X, 0, m.spot.At.Z, float32(m.spot.Yaw), moved, Dest{ID: m.matchID})
	m.done <- nil
}

// pendingMatches hands off those waiting for an item call to settle.
func (i *Instance) pendingMatches() {
	for _, id := range slices.Clone(i.order) {
		if p := i.players[id]; p.toMatch != nil && p.itemCalls == 0 {
			m := *p.toMatch
			p.toMatch = nil
			i.goToMatch(m)
		}
	}
}

// fighting is whether the match lets its fighters attack and use skills: in a round or a battle's fight, not before or after.
func (i *Instance) fighting() bool { return i.mode().fighting() }

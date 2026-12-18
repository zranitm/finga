package instance

import (
	"cmp"
	"encoding/binary"
	"maps"
	"math"
	"slices"

	"finga/internal/application/world/bots"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	"finga/internal/model/sim"
	model "finga/internal/model/world"
)

// kitted is pl as the match fights: the class's kit at its level, every skill it learns at its last stage with its traits, full HP and energy, at its side's spot, with no timers.
func (i *Instance) kitted(pl model.Player, f *fighter) model.Player {
	class, _ := i.data.Class(pl.Class)
	kit, _ := i.data.Kit(pl.Class)
	spot := i.m.Sides[f.side][f.slot]
	traits := pl.Skills.Traits
	if f.bot != nil {
		traits = f.bot.Build.Traits
	}
	pl.Level, pl.Exp = kit.Level, 0
	pl.Points = model.Points{Spent: subStats(kit.Own, i.data.StartClass().BaseStats)}
	pl.Skills = model.Skills{Points: map[string]int{}, Traits: map[string]string{}}
	for _, s := range i.data.Skills() {
		if !class.Learnable(s) || s.Granted {
			continue
		}
		pl.Skills.Points[s.ID] = max(s.Stages[len(s.Stages)-1].At, 1)
		if t, ok := traits[s.ID]; ok {
			pl.Skills.Traits[s.ID] = t
		}
	}
	pl.Worn = model.Worn{}
	for _, w := range kit.Worn {
		it, _ := i.data.Item(w.Item)
		pl.Worn.Items = append(
			pl.Worn.Items,
			model.WornItem{
				Template: it.ID,
				Stats:    progression.Rolled(it.Rolls, func(r gamedata.Range) int { return (r.Min + r.Max) / 2 }),
			},
		)
	}
	pl.HP, pl.Energy = math.MaxInt32, i.data.Energy().Max
	pl.X, pl.Y, pl.Z, pl.Yaw = spot.At.X, 0, spot.At.Z, float32(spot.Yaw)
	pl.Timers = model.SkillTimers{}
	return pl
}

func subStats(a, b gamedata.Stats) gamedata.Stats {
	return gamedata.Stats{
		STR: a.STR - b.STR,
		DEX: a.DEX - b.DEX,
		INT: a.INT - b.INT,
		AGI: a.AGI - b.AGI,
		VIT: a.VIT - b.VIT,
	}
}

// joinMatch is a fighter's arrival: kitted at their side's spot, told the match and their sheet; false for one the match doesn't have, or has had: arrived already, or gone.
func (i *Instance) joinMatch(j *joinMsg) bool {
	f, ok := i.match.fighters[j.player.ID]
	if !ok || f.arrived || f.gone || i.match.phase == model.PhaseResult || f.bot == nil && j.player.Back == nil {
		return false
	}
	f.arrived, f.name, f.class = true, j.player.Name, j.player.Class
	j.player = i.kitted(j.player, f)
	return true
}

// welcome replaces an arrived fighter's sheet and timers with the kit's, and has the match told as the tick ends: everyone hears it again, as only an arrival names its fighter.
func (i *Instance) welcome(p *player) {
	i.match.tell = true
	i.retime(p)
}

// retime tells the player their sheet and timers, which replace the ones the client holds.
func (i *Instance) retime(p *player) {
	s := i.stats(p)
	p.derived = s.Derived
	t := i.timersOf(p, i.now)
	i.only(
		p,
		i.deps.Push.StatsChanged(model.StatsChanged{Sheet: &s.Sheet, HP: p.HP, MaxHP: p.derived.MaxHP, Timers: &t}),
	)
}

// settleLeavers ends the match for the other side once a side has no one left on the map or every player of it has left, and closes it with no outcome when it expected players and none came; a match of bots alone runs. True when it ended.
func (i *Instance) settleLeavers() bool {
	mt := i.match
	if mt.phase == model.PhaseResult {
		return false
	}
	gone := [2]bool{true, true}
	for _, f := range mt.fighters {
		if !f.gone {
			gone[f.side] = false
		}
	}
	switch {
	case mt.players && !i.someoneCame():
		i.closeMatch() // nobody to rate: no outcome
		return true
	case gone[0] || i.allLeft(0):
		i.endMatch(2)
		return true
	case gone[1] || i.allLeft(1):
		i.endMatch(1)
		return true
	}
	return false
}

// allLeft reports whether side s had players and every one has left: it concedes, as a 1v1 forfeit does, its stand-ins playing for nobody.
func (i *Instance) allLeft(s int) bool {
	had := false
	for _, f := range i.match.fighters {
		if f.side == s && f.bot == nil {
			if !f.left {
				return false
			}
			had = true
		}
	}
	return had
}

// someoneCame reports whether any player came to the match.
func (i *Instance) someoneCame() bool {
	for _, f := range i.match.fighters {
		if f.bot == nil && f.arrived {
			return true
		}
	}
	return false
}

// standIn has a bot of the spec's stand-in tier take a team fighter's place the tick they leave before the outcome: their body as it stands, with their class, name, HP and energy, or a fresh one at their spot for one who never came, down if they were, getting up in a battle when they would have; the tier's build for the class, as a bot plays from its order. Its arrival tells everyone the match with the slot now the bot's. Nothing outside a team mode, once decided, or for a side's last player, whose side concedes.
func (i *Instance) standIn(id kernel.CharacterID, body *player) {
	mt := i.match
	f := mt.fighters[id]
	if mt.Mode.Team <= 1 || mt.phase == model.PhaseResult || f.bot != nil || i.allLeft(f.side) {
		return
	}
	name, class := f.name, f.class
	if !f.arrived {
		name, class = i.freeName(), i.fewestOn(f.side)
	}
	builds := i.data.Pvp().Bots.Builds[class]
	build := builds[int(binary.BigEndian.Uint32(id[12:])%uint32(len(builds)))] //nolint:gosec // a handful of builds
	b := &model.Bot{
		ID:    kernel.NewCharacterID(),
		Name:  name,
		Class: class,
		Tier:  i.tierOf(mt.Spec.StandIn).ID,
		Build: model.Build{Bar: build.Bar},
	}
	mt.fighters[b.ID] = &fighter{side: f.side, slot: f.slot, bot: b, standsFor: id}
	mt.order[f.side][f.slot] = b.ID
	if mt.ring == nil {
		mt.ring = bots.NewRing(i.ticksFor(gamedata.BotMemory))
	}
	look := model.BotLook(i.data.Pieces(), i.classOf(class).Weapon, b.ID)
	i.add(
		&joinMsg{
			player: model.Player{ID: b.ID, Name: name, Class: class, Look: look},
			sink:   botSink{},
			done:   make(chan error, 1),
		},
	)
	p, ok := i.players[b.ID]
	if !ok {
		return
	}
	if body != nil {
		st := body.state
		st.VX, st.VY, st.VZ, st.Move, st.Held, st.Slow = 0, 0, 0, sim.Move{}, 0, sim.Slow{}
		p.state, p.aim = st, body.aim
		p.HP, p.Energy = min(body.HP, p.derived.MaxHP), body.Energy
		if body.dead { // the downs settle before anyone leaves a tick, so a body at 0 HP is down already
			p.HP, p.dead, p.deadUntil = 0, true, body.deadUntil
		}
		p.changed, p.moved = true, true
	}
}

// freeName is the first bot name no fighter in the match has.
func (i *Instance) freeName() string {
	names := i.data.Pvp().Bots.Names
	for _, n := range names {
		if !slices.ContainsFunc(
			slices.Collect(maps.Values(i.match.fighters)),
			func(f *fighter) bool { return f.name == n },
		) {
			return n
		}
	}
	return names[0]
}

// fewestOn is the bot class side s has the fewest of, the first in order on a tie.
func (i *Instance) fewestOn(s int) kernel.Class {
	classes := slices.Sorted(maps.Keys(i.data.Pvp().Bots.Builds))
	count := func(c kernel.Class) int {
		return len(
			slices.DeleteFunc(
				slices.Clone(i.match.order[s]),
				func(id kernel.CharacterID) bool { return i.match.fighters[id].class != c },
			),
		)
	}
	return slices.MinFunc(classes, func(a, b kernel.Class) int { return cmp.Compare(count(a), count(b)) })
}

// classOf is a class by id.
func (i *Instance) classOf(id kernel.Class) gamedata.Class {
	c, _ := i.data.Class(id)
	return c
}

// goBack hands a player in a match back to their return point as they were there, their timers counting on; a bot just goes.
func (i *Instance) goBack(p *player) {
	f := i.match.fighters[p.ID]
	f.gone = true
	if p.bot != nil {
		i.detach(p.ID)
		return
	}
	back := *p.Back
	target, _ := i.data.Map(back.MapID)
	moved := back.Player
	moved.Connection = p.Connection
	i.leave(
		p,
		target,
		moved.X,
		moved.Y,
		moved.Z,
		moved.Yaw,
		moved,
		Dest{ID: target.ID, Channel: back.Channel},
		i.worldStats(moved),
	)
}

// worldStats is the sheet, HP and timers of pl back on a world map, which replace the match's.
func (i *Instance) worldStats(pl model.Player) any {
	class, _ := i.data.Class(pl.Class)
	now := i.now
	s := StatsOf(
		i.data,
		class,
		pl.Level,
		pl.Points,
		pl.Skills,
		pl.Worn,
		BuffsOf(i.data, pl.Timers, now),
		i.tuning.TickInterval,
	)
	s.Sheet.Buffs = BuffViewsOf(pl.Timers, pl.ID, now)
	t := pl.Timers.Clone()
	return i.deps.Push.StatsChanged(
		model.StatsChanged{Sheet: &s.Sheet, HP: min(pl.HP, s.Derived.MaxHP), MaxHP: s.Derived.MaxHP, Timers: &t},
	)
}

// forfeit takes the player out of the match: before the outcome it's a loss, which ends a match whose side has no one left.
func (i *Instance) forfeit(m forfeitMsg) {
	p, ok := i.players[m.id]
	if !ok || p.Connection != m.conn {
		m.done <- kernel.ErrPvpNotInMatch
		return
	}
	if i.match.phase != model.PhaseResult {
		i.match.fighters[p.ID].left = true
		i.standIn(p.ID, p)
	}
	i.goBack(p)
	i.settleLeavers()
	m.done <- nil
}

// leftMatch marks a fighter who left the map some other way than the outcome, logged out or dropped, body as they were; in a team mode a stand-in takes it.
func (i *Instance) leftMatch(id kernel.CharacterID, body *player) {
	if f, ok := i.match.fighters[id]; ok && !f.gone {
		f.gone, f.away = true, 0
		if i.match.phase != model.PhaseResult {
			f.left = true
			i.standIn(id, body)
		}
		i.settleLeavers()
	}
}

// allies are who p's heals and party buffs reach: in a match, the live fighters on p's side; elsewhere, their party's members alive on the map.
func (i *Instance) allies(p *player) []*player {
	if !i.mode().pvp() {
		return i.present(p, i.deps.Parties.Party(p.ID))[1:]
	}
	var out []*player
	for _, id := range i.order {
		if a := i.players[id]; id != p.ID && !a.dead && i.side(id) == i.side(p.ID) {
			out = append(out, a)
		}
	}
	return out
}

// fighterOf is id's place in the match; false outside one, nil-safe.
func (m *match) fighterOf(id kernel.CharacterID) (*fighter, bool) {
	if m == nil {
		return nil, false
	}
	f, ok := m.fighters[id]
	return f, ok
}

// side is the player's side in the match, 1 or 2; 0 outside one.
func (i *Instance) side(id kernel.CharacterID) int { return i.mode().side(id) }

// enemies reports whether a and b fight each other: in a match, players on the other side; elsewhere never.
func (i *Instance) enemies(a, b kernel.CharacterID) bool {
	sa, sb := i.side(a), i.side(b)
	return sa != 0 && sb != 0 && sa != sb
}

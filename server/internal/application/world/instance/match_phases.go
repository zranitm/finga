package instance

import (
	"slices"
	"time"

	"finga/internal/model/kernel"
	"finga/internal/model/sim"
	model "finga/internal/model/world"
)

// matchState is the match as its fighters see it now.
func (i *Instance) matchState() model.MatchState {
	mt := i.match
	st := model.MatchState{Match: mt.Spec.ID, Mode: mt.Mode.ID, Phase: mt.phase, Round: mt.round, Wins: mt.wins}
	if mt.battle != nil {
		mt.battle.view(&st)
	}
	if mt.ends > i.tick {
		st.EndsIn = time.Duration(mt.ends-i.tick) * i.tuning.TickInterval
	}
	for s, side := range mt.order {
		for _, id := range side {
			f := mt.fighters[id]
			st.Sides[s] = append(
				st.Sides[s],
				model.MatchFighter{ID: id, Name: f.name, Class: f.class, Bot: f.bot != nil, Away: f.away != 0},
			)
		}
	}
	return st
}

// enterPhase moves the match to phase for d, told as the tick ends; a countdown, or a battle's fight, puts on the builds sent since the last.
func (i *Instance) enterPhase(phase model.MatchPhase, d time.Duration) {
	if phase == model.PhaseCountdown || phase == model.PhaseFight && i.match.battle != nil {
		i.wearBuilds()
	}
	i.match.phase, i.match.ends, i.match.tell = phase, i.tick+i.ticksFor(d), true
}

// tellMatch tells everyone on the map the match once a tick, as the tick left it, when something in it changed.
func (i *Instance) tellMatch() {
	if mt := i.match; mt.tell {
		mt.tell = false
		i.everyone(i.matchState())
	}
}

// stepMatch runs the match's clock at the tick's start: prep and between into a countdown, the countdown into a round, a round out of time to its outcome, and the result out. A battle's prep goes straight into its fight, which stepBattle ends.
func (i *Instance) stepMatch() {
	mt := i.match
	if i.tick < mt.ends {
		return
	}
	switch mt.phase {
	case model.PhasePrep:
		var missing []kernel.CharacterID
		for _, side := range mt.order {
			for _, id := range side {
				if f := mt.fighters[id]; !f.arrived && f.bot == nil {
					f.left, f.gone = true, true // their transfer never landed
					missing = append(missing, id)
				}
			}
		}
		if i.someoneCame() {
			for _, id := range missing {
				i.standIn(id, nil)
			}
		}
		switch {
		case i.settleLeavers():
		case mt.battle != nil:
			i.enterPhase(model.PhaseFight, mt.rules.Battle.Length)
		default:
			i.enterPhase(model.PhaseCountdown, mt.rules.Rounds.Countdown)
		}
	case model.PhaseCountdown:
		i.enterPhase(model.PhaseFight, mt.Mode.Rounds.Length)
	case model.PhaseFight:
		if mt.battle != nil {
			return // stepBattle ends it, once its last second has scored
		}
		i.endRound(i.onTime())
	case model.PhaseBetween:
		mt.round++
		i.resetRound()
		i.enterPhase(model.PhaseCountdown, mt.rules.Rounds.Countdown)
	case model.PhaseResult:
		i.closeMatch()
	}
}

// judgeRound ends the round when a whole side is down or gone: the other side takes it, and an even round when both are. A battle has no rounds: its downed get up.
func (i *Instance) judgeRound() {
	if i.match.battle != nil || i.match.phase != model.PhaseFight {
		return
	}
	out := [2]bool{i.sideOut(0), i.sideOut(1)}
	switch {
	case out[0] && out[1]:
		i.endRound(0)
	case out[0]:
		i.endRound(2)
	case out[1]:
		i.endRound(1)
	}
}

// sideOut is whether every fighter of side s is down or gone.
func (i *Instance) sideOut(s int) bool {
	for _, id := range i.match.order[s] {
		if p, ok := i.players[id]; ok && !p.dead && !i.match.fighters[id].gone {
			return false
		}
	}
	return true
}

// onTime is a round's winner on time: the side with the larger share of its HP, 0 for equal shares.
func (i *Instance) onTime() int {
	var share [2]float64
	for s, side := range i.match.order {
		hp, most := 0, 0
		for _, id := range side {
			if p, ok := i.players[id]; ok && !i.match.fighters[id].gone {
				hp, most = hp+p.HP, most+p.derived.MaxHP
			}
		}
		if most > 0 {
			share[s] = float64(hp) / float64(most)
		}
	}
	switch {
	case share[0] > share[1]:
		return 1
	case share[1] > share[0]:
		return 2
	}
	return 0
}

// endRound gives the round to winner (0 for none), then ends the match when a side has won enough rounds, or the most are played and the side with more wins takes it (a draw only when they are level), else waits between rounds.
func (i *Instance) endRound(winner int) {
	mt := i.match
	if winner > 0 {
		mt.wins[winner-1]++
	}
	need := mt.Mode.Rounds.BestOf/2 + 1
	switch {
	case mt.wins[0] >= need:
		i.endMatch(1)
	case mt.wins[1] >= need:
		i.endMatch(2)
	case mt.round >= mt.Mode.Rounds.Most:
		i.endMatch(moreWins(mt.wins))
	default:
		i.enterPhase(model.PhaseBetween, mt.rules.Rounds.Between)
	}
}

// moreWins is the side with more round wins, 0 when they are level.
func moreWins(wins [2]int) int {
	switch {
	case wins[0] > wins[1]:
		return 1
	case wins[1] > wins[0]:
		return 2
	}
	return 0
}

// endMatch decides the match for winner, 0 a draw, reports it, and shows the outcome.
func (i *Instance) endMatch(winner int) {
	mt := i.match
	mt.winner = winner
	r := model.MatchResult{
		Match:   mt.Spec.ID,
		Mode:    mt.Mode.ID,
		Started: mt.started,
		Ended:   i.now,
		Winner:  winner,
		Wins:    mt.wins,
	}
	if mt.battle != nil {
		r.Score = mt.battle.score
	}
	for s, side := range mt.order {
		for _, id := range side {
			f := mt.fighters[id]
			if left := f.standsFor; !left.IsZero() {
				id, f = left, mt.fighters[left] // the slot is the leaver's: pvp rates them
			}
			fr := model.FighterResult{Left: f.left, Downs: f.downs, Away: f.left || f.away != 0}
			if f.bot != nil {
				fr.Tier = f.bot.Tier
			} else {
				fr.Character = id
			}
			r.Sides[s] = append(r.Sides[s], fr)
		}
	}
	mt.Results.Ended(r)
	i.enterPhase(model.PhaseResult, mt.rules.Result)
}

// resetRound puts every fighter back at their spot, up, with full HP and energy, and nothing running on them: no cooldown, buff, shield, status, dodge, block or action.
func (i *Instance) resetRound() {
	for _, id := range slices.Clone(i.order) {
		p := i.players[id]
		f := i.match.fighters[id]
		spot := i.m.Sides[f.side][f.slot]
		if w := p.waitingCast; w != nil {
			w.done <- kernel.ErrMatchNotStarted
			p.waitingCast = nil
		}
		p.dead, p.deadUntil = false, 0
		p.action, p.windUps, p.attackQueued = action{}, nil, false
		p.moveMark, p.dodgeUntil, p.blockUntil, p.invulnUntil = nil, 0, 0, 0
		p.statuses.Clear()
		p.skillReady, p.buffs = map[string]uint64{}, map[string]buff{}
		p.held, p.pending = sim.Input{}, p.pending[:0]
		p.state = i.standing(spot.At.X, 0, spot.At.Z, float32(spot.Yaw))
		p.aim = float32(spot.Yaw)
		p.Energy, p.spentAhead = i.data.Energy().Max, nil
		p.derived = i.derive(p)
		p.HP = p.derived.MaxHP
		p.changed, p.moved = true, true
		i.everyone(model.Respawned{
			ID:    p.ID,
			MapID: i.m.ID,
			X:     p.state.X,
			Y:     p.state.Y,
			Z:     p.state.Z,
			HP:    p.HP,
			Yaw:   float32(spot.Yaw),
		})
		i.retime(p)
	}
}

// closeMatch takes everyone back to where they came from and stops the instance.
func (i *Instance) closeMatch() {
	for _, id := range slices.Clone(i.order) {
		if f := i.match.fighters[id]; f.away != 0 {
			f.gone = true
			conn := i.players[id].Connection
			i.remove(id) // saved where they came from, which their next login lands on
			i.mover.Dropped(i, id, conn)
			continue
		}
		i.goBack(i.players[id])
	}
	i.match.phase = model.PhaseResult
	i.ended.Store(true)
	i.cancel()
}

package instance

import (
	"time"

	"finga/internal/application/world/loot"
	"finga/internal/model/gamedata"
	"finga/internal/model/progression"
	model "finga/internal/model/world"
)

// present is the killer and their party's other members alive on this map, who share a kill.
func (i *Instance) present(killer *player, party model.Party) []*player {
	out := []*player{killer}
	for _, id := range party.Members {
		if m, ok := i.players[id]; ok && id != killer.ID && !m.dead {
			out = append(out, m)
		}
	}
	return out
}

// claim is who may own a kill's drops: the killer, in turn with their party's members alive on this map.
func (i *Instance) claim(killer *player, id uint64, mob gamedata.Mob, x, y, z float64) loot.Kill {
	party := i.deps.Parties.Party(killer.ID)
	k := loot.Kill{MobID: id, Mob: mob, X: x, Y: y, Z: z, Killer: ownerOf(killer), Party: party}
	for _, m := range i.present(killer, party) {
		k.Eligible = append(k.Eligible, ownerOf(m))
	}
	return k
}

func ownerOf(p *player) loot.Owner {
	return loot.Owner{ID: p.ID, Account: p.Account, Name: p.Name, Sink: p.sink}
}

// shareExp splits a kill's EXP among the killer's live party on this map.
func (i *Instance) shareExp(killer *player, base int64) {
	i.splitExp(i.present(killer, i.deps.Parties.Party(killer.ID)), base)
}

// splitExp gives base, plus 10% per sharer past the first, to the sharers in equal shares; the first takes what doesn't divide.
func (i *Instance) splitExp(sharers []*player, base int64) {
	n := int64(len(sharers))
	total := base * (10 + n - 1) / 10
	share := total / n
	rem := total - share*n
	for k, m := range sharers {
		amt := share
		if k == 0 {
			amt += rem
		}
		i.award(m, amt)
	}
}

// award gives a player EXP; each level gained gives its stat and skill points to spend, and a level-up restores HP, tells the party, and is saved at once.
func (i *Instance) award(p *player, amount int64) {
	if amount <= 0 {
		return
	}
	a := progression.AwardExp(i.data, progression.Progress{Level: p.Level, Exp: p.Exp}, amount)
	p.Level, p.Exp = a.Progress.Level, a.Progress.Exp
	i.only(p, i.deps.Push.ExpGained(model.ExpGained{Amount: amount, Exp: p.Exp}))
	if a.LevelsGained == 0 {
		return
	}
	p.Points.Unspent += a.LevelsGained * i.data.StatRules().PointsPerLevel
	p.Skills.Unspent += a.LevelsGained * i.data.StatRules().SkillPointsPerLevel
	s := i.stats(p)
	p.derived = s.Derived
	p.HP = p.derived.MaxHP
	p.changed = true
	i.only(
		p,
		i.deps.Push.LevelUp(model.LevelUp{
			ID: p.ID, Name: p.Name, Class: p.Class, Level: p.Level, Exp: p.Exp, Stats: s.Own,
			HP: p.HP, MaxHP: p.derived.MaxHP, Sheet: s.Sheet,
		}),
	)
	i.tellParty(p, i.m.ID, i.channel)
	i.checkpoint(p)
	i.grantFeats(p, func(w gamedata.FeatWhen) bool { return w.Level > 0 && w.Level <= p.Level })
}

// retellParties tells every player's state again once the party stream subscribed again: a party that changed during the break may not have heard it.
func (i *Instance) retellParties() {
	epoch := i.deps.Parties.Epoch()
	if epoch == i.epoch {
		return
	}
	i.epoch = epoch
	for _, id := range i.order {
		i.tellParty(i.players[id], i.m.ID, i.channel)
	}
}

func (i *Instance) tellParty(p *player, mapID string, channel int) {
	if p.bot != nil {
		return
	}
	level := p.Level
	if p.Back != nil { // a match's kit level isn't theirs
		level = p.Back.Player.Level
	}
	i.deps.Parties.Update(
		model.MemberUpdate{
			ID:      p.ID,
			MapID:   mapID,
			Channel: channel,
			Class:   p.Class,
			Level:   level,
			HP:      p.HP,
			MaxHP:   p.derived.MaxHP,
		},
	)
	p.toldHP, p.toldMaxHP, p.toldAt = p.HP, p.derived.MaxHP, i.tick
}

// hpEvery is how often at most the party hears a member's HP alone: their frame's bar needs no more, and every update goes to every member.
const hpEvery = 250 * time.Millisecond

// tellHP tells the party of each player whose HP or max HP changed since it last heard: at once when they went down or got up or their max HP changed, else once hpEvery has passed since it last heard of them, so the newest HP always follows within it.
func (i *Instance) tellHP() {
	every := i.ticksFor(hpEvery)
	for _, id := range i.order {
		p := i.players[id]
		if p.bot != nil || p.HP == p.toldHP && p.derived.MaxHP == p.toldMaxHP {
			continue
		}
		if p.derived.MaxHP != p.toldMaxHP || (p.HP == 0) != (p.toldHP == 0) || i.tick-p.toldAt >= every {
			i.tellParty(p, i.m.ID, i.channel)
		}
	}
}

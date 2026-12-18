package instance

import (
	"math"
	"slices"
	"time"

	"finga/internal/application/world/mobs"
	"finga/internal/model/gamedata"
	"finga/internal/model/progression"
	"finga/internal/model/sim"
	model "finga/internal/model/world"
)

const (
	thousandths      = 1000
	respawnDelay     = 3 * time.Second
	respawnHPPercent = 50
	knockback        = 0.5  // metres a mob's hit pushes a player away from it
	knockbackVY      = 6.25 // m/s it hops them up
)

// RespawnHP is the HP a dead character comes back with.
func RespawnHP(maxHP int) int { return max(1, maxHP*respawnHPPercent/100) }

func (i *Instance) ticksFor(d time.Duration) uint64 { return model.TicksIn(d, i.tuning.TickInterval) }

// regen gives each living player a second of HP regen, in towns too.
func (i *Instance) regen() {
	if !i.mode().regens() {
		return // a match's fighters heal by its rules alone
	}
	for _, id := range i.order {
		p := i.players[id]
		if p.dead {
			continue
		}
		if regained(&p.HP, &p.hpCarry, p.derived.HPRegen, p.derived.MaxHP) {
			p.changed = true
		}
	}
}

// regained adds a second of perSecond to v, held to most, carrying the fraction in thousandths so small rates add up exactly; the carry empties at the maximum.
func regained(v, carry *int, perSecond float64, most int) bool {
	if *v >= most {
		*carry = 0
		return false
	}
	*carry += int(math.Round(perSecond * thousandths))
	gain := *carry / thousandths
	*carry %= thousandths
	if gain == 0 {
		return false
	}
	*v = min(*v+gain, most)
	if *v == most {
		*carry = 0
	}
	return true
}

// resolveAttacks swings each queued attack once its player's next attack may start, so one sent a little early is not lost; a status that blocks acting drops it. A swing in a town lands on no one (strike lands nothing from there) but gives its energy, so a combo can be practised.
func (i *Instance) resolveAttacks() {
	for _, id := range i.order {
		p := i.players[id]
		if !p.attackQueued || p.action.nextStart(attackAction) > i.tick {
			continue
		}
		p.attackQueued = false
		if p.dead || !i.fighting() || p.statuses.Blocks(gamedata.BlocksAct) {
			continue
		}
		a, power := p.class.Attack, model.PlayerAttacker(p.derived, p.class.Attack.Damage)
		length := model.TicksIn(a.Length, i.tuning.TickInterval)
		p.aimAt(p.attackAim)
		i.atSource(
			model.EntityRef{Player: p.ID},
			i.deps.Push.AttackUsed(model.AttackUsed{Attacker: p.ID, Length: length, Aim: p.aim}),
		) // before begin: a hit at share 0 lands now, and a watcher times its Damage by this attack
		i.seenStarting(
			p,
			i.tick,
			length,
			a.Timing,
			false,
			true,
			a.Shape,
			model.EntityRef{},
			gamedata.Move{},
		) // the next swing comes at the end, which a skill cut in at the cancel point beats; AttackUsed shows no target
		i.begin(p, attackAction, i.tick, length, a.Timing, true, func() {
			if i.strike(
				p,
				p.attackTarget,
				mobs.Strike{Shape: a.Shape, Most: 1, Power: power},
				a.Damage,
				gamedata.Inflict{},
			) ||
				i.m.TownAt(p.state.X, p.state.Z) {
				i.gainEnergy(p) // a basic attack that reaches a mob, hit or MISS, or one swung in a town
			}
		})
	}
}

// plunged lands p's plunge: every mob within the plunge's radius of where they came down takes its multiple of their basic attack as one hit, the swing a basic attack's, which gives energy if it reaches a mob and puts both sides in combat through its Damage events; a plunge with nothing below just lands.
func (i *Instance) plunged(p *player) {
	rules, a := i.data.Plunge(), p.class.Attack
	if p.dead || !i.fighting() {
		return
	}
	length := model.TicksIn(rules.After, i.tuning.TickInterval)
	t := gamedata.Timing{Length: rules.After, Cancel: a.Cancel, Ready: a.Ready}
	shape := gamedata.Shape{Kind: gamedata.AreaShape, Radius: rules.Radius}
	power := model.PlayerAttacker(p.derived, a.Damage).Times(rules.Damage)
	i.atSource(
		model.EntityRef{Player: p.ID},
		i.deps.Push.AttackUsed(model.AttackUsed{Attacker: p.ID, Length: length, Aim: p.aim}),
	)
	i.seenStarting(p, i.tick, length, t, false, true, shape, model.EntityRef{}, gamedata.Move{})
	i.begin(p, attackAction, i.tick, length, t, true, func() {
		if i.strike(
			p,
			model.EntityRef{},
			mobs.Strike{Shape: shape, Most: math.MaxInt, Power: power},
			a.Damage,
			gamedata.Inflict{},
		) {
			i.gainEnergy(p)
		}
	})
}

// credit tells the map the damage p's blows did, tallies what the boss took, and drops, shares EXP and counts each kill; a beaten boss pays out by damage.
func (i *Instance) credit(p *player, blows []mobs.Blow) {
	for _, b := range blows {
		i.blow(b.Damage)
		boss := i.bossUpAs(b.Damage.Target.Mob)
		if boss != nil {
			boss.up.dealt[p.ID] += b.Dealt
		}
		switch k := b.Killed; {
		case k == nil:
		case boss != nil:
			i.bossFell(boss, p, k)
		default:
			kill := i.claim(p, k.ID, k.Mob, k.X, k.Y, k.Z)
			i.ground.Roll(kill)
			i.ground.Gold(kill)
			i.shareExp(p, k.Mob.Exp)
			i.countKill(p, k.Mob.ID)
		}
	}
}

// blockEnergy gives p a block's energy, up to the most a player holds, at the first attack a use of it stops.
func (i *Instance) blockEnergy(p *player) {
	if p.blockGave {
		return
	}
	e := i.data.Energy()
	p.Energy, p.blockGave = min(p.Energy+e.PerBlock, e.Max), true
}

// gainEnergy gives p a basic attack's energy, up to the most a player holds.
func (i *Instance) gainEnergy(p *player) {
	e := i.data.Energy()
	p.Energy = min(p.Energy+e.PerAttack, e.Max)
}

// mobHits lands this tick's mob attacks on the players outside their hit guard; a dodge lets one through, and else a block stops a blockable one from the front.
func (i *Instance) mobHits() {
	guard := i.ticksFor(i.data.MobRules().HitGuard)
	front := i.data.Block().Front
	for _, l := range i.arena.Landings() {
		for _, h := range l.Hits {
			if p, ok := i.players[h.Player]; ok && !p.dead && p.nextHit <= i.tick &&
				!i.m.TownAt(p.state.X, p.state.Z) { // a town's safe, even from a blow already flying
				dealt := i.arena.Roll(l, p.ID, p.statuses.Defending(model.PlayerDefender(p.derived)))
				if p.dodging(i.tick) { // it passes through: no damage, knockback or guard
					i.blow(model.Damage{Source: dealt.Source, Target: dealt.Target, Dodge: true})
					p.dodged, p.dodgedSeq = true, p.lastSeq
					continue
				}
				if !l.Unblockable && p.guards(i.tick, h.DX, h.DZ, front) { // no damage, knockback, status or guard
					i.blow(model.Damage{Source: dealt.Source, Target: dealt.Target, Block: true})
					i.blockEnergy(p)
					p.blocked, p.blockedSeq = true, p.lastSeq
					continue
				}
				i.mobHit(p, dealt, h, guard, l.Inflicts)
			}
		}
	}
}

// mobHit lands a mob's blow on p, which pushes them away from the mob along the hit's way, stopped by solids and the mobs, and hops them up; it shatters a freeze, wakes a sleeper, and puts on what the attack inflicts.
func (i *Instance) mobHit(p *player, dealt model.Damage, h mobs.Hit, guard uint64, inflicts []model.Infliction) {
	dead := false
	if !dealt.Miss {
		dealt, dead = model.Land(dealt, struck{i, p}, 1)
	}
	i.blow(dealt)
	p.nextHit = i.tick + guard // a hit shows it as invulnerability
	if dealt.Miss {
		return // a dodge keeps the player where they are, without the hurt blink
	}
	p.invulnUntil = p.nextHit
	p.changed = true // the Delta carries the invulnerability's start, and what the hit inflicts
	// the mobs as they stand, so a blow never knocks a player into one
	g := i.m.Geometry.Blocking(i.arena.Blockers())
	p.state = sim.Push(p.state, h.DX*knockback, h.DZ*knockback, g, i.params)
	p.state.VY = knockbackVY
	p.state.OnGround = false
	p.moved = true
	if dead {
		i.kill(p) // which ends a teleport as a death, not a hit
		return
	}
	p.statuses.Wake(i.tick)
	for _, in := range inflicts {
		i.inflict(p, in)
	}
	i.restrain(
		p,
		i.tick+1,
	) // the hold and slow the next input steps with, so the Delta's one correction for the blow carries them
	i.cancelTeleport(p, model.TeleportHit)
}

// rescue takes a player who fell out of the map back to its spawn, or a fighter to their spot, alive and with nothing lost; the Delta corrects the client.
func (i *Instance) rescue(p *player) {
	i.log.Warn(
		"a player fell out of the map; it took them back to its spawn",
		"character_id",
		p.ID,
		"map_id",
		i.m.ID,
		"x",
		p.state.X,
		"y",
		p.state.Y,
		"z",
		p.state.Z,
	)
	at, yaw := i.m.PlayerSpawn, i.m.SpawnYaw
	if f, ok := i.match.fighterOf(p.ID); ok {
		spot := i.m.Sides[f.side][f.slot]
		at, yaw = spot.At, spot.Yaw
	}
	p.state = i.standing(at.X, 0, at.Z, float32(yaw)) // the action runs on, as through a knockback
	p.moveMark = nil                                  // but a skill's move, ended with the state, doesn't start from the spawn
}

// kill is p out of HP: dead on a world map, fallen in a match, down once the tick's hits have all landed.
func (i *Instance) kill(p *player) { i.mode().kill(i, p) }

// die is p's death on a world map: the action, the statuses, the energy and the exp it costs, and a trade it ends.
func (i *Instance) die(p *player) {
	p.HP = 0
	p.dead = true
	p.deadUntil = i.tick + i.ticksFor(respawnDelay)
	p.held = sim.Input{}
	p.pending = p.pending[:0]
	if len(p.buffs) > 0 { // buffs end at death
		clear(p.buffs)
		i.restat(p)
	}
	p.action, p.windUps = action{}, nil // the action ends, and a hit still to land with it
	p.Energy, p.spentAhead = 0, nil     // and the energy goes
	// and a skill's move, dodge and block, and the statuses with their hold on the body
	p.moveMark, p.state.Move, p.dodgeUntil, p.blockUntil = nil, sim.Move{}, 0, 0
	p.statuses.Clear()
	p.state.Held, p.state.Slow = 0, sim.Slow{}
	i.cancelTeleport(p, model.TeleportDied)
	i.breakTrade(p, model.TradeDied)
	progress := progression.DeathPenalty(i.data, progression.Progress{Level: p.Level, Exp: p.Exp})
	if progress.Exp != p.Exp {
		i.only(p, i.deps.Push.ExpGained(model.ExpGained{Amount: progress.Exp - p.Exp, Exp: progress.Exp}))
	}
	p.Exp = progress.Exp
	p.changed = true
	i.everyone(i.deps.Push.Died(model.Died{ID: p.ID, X: p.state.X, Y: p.state.Y, Z: p.state.Z}))
}

// deathsAndRespawns revives the dead at the town spawn, handing off those on another map; a battle's downed get up in their base.
func (i *Instance) deathsAndRespawns() {
	for _, id := range slices.Clone(i.order) {
		p := i.players[id]
		if !p.dead || p.deadUntil > i.tick {
			continue
		}
		if i.mode().revive(i, p) {
			continue
		}
		p.dead = false
		p.HP = RespawnHP(p.derived.MaxHP)
		p.changed = true
		town, up, upYaw := i.data.GetUp(i.m, p.state.X, p.state.Z)
		yaw := float32(upYaw)
		if town == i.m { // a region revives its own dead
			p.state = i.standing(up.X, 0, up.Z, yaw)
			i.everyone(
				i.deps.Push.Respawned(
					model.Respawned{
						ID:    p.ID,
						MapID: i.m.ID,
						X:     p.state.X,
						Y:     p.state.Y,
						Z:     p.state.Z,
						HP:    p.HP,
						Yaw:   yaw,
					},
				),
			)
			i.tellParty(p, i.m.ID, i.channel)
			p.moved = true
			continue
		}
		// The player leaves before the broadcast, so tell them directly.
		at := standOn(town, i.params, up.X, 0, up.Z, yaw)
		respawned := i.deps.Push.Respawned(
			model.Respawned{ID: p.ID, MapID: town.ID, X: at.X, Y: at.Y, Z: at.Z, HP: p.HP, Yaw: yaw},
		)
		i.everyone(respawned)
		p.sink.Send(i.tick, respawned)
		i.handOff(p, town, at.X, at.Z, yaw)
	}
}

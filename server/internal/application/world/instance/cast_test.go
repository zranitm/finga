package instance_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/instance"
	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
	"finga/internal/shared/sim"
	"finga/pkg/transient"
)

// skillData is the shipped data with a heal the Beginner teaches and a buff the Warrior teaches: Mend heals the caster and the nearest party member within 3.75 m by magic attack × 2, for 3 energy; Rally adds 50 physical attack for 2 s, for 2 energy.
func skillData(t *testing.T) *gamedata.Data {
	t.Helper()
	return skillDataWith(t, nil)
}

// skillDataWith is skillData with more edits, each made after skillData's own to its file.
func skillDataWith(t *testing.T, more map[string]func(string) string) *gamedata.Data {
	t.Helper()
	edits := map[string]func(string) string{
		"classes.yaml": func(s string) string {
			s = edit(
				t,
				"skills: [strike, throw, spark, second_wind, lunge, roll_back, break_free, guard]",
				"skills: [strike, throw, spark, second_wind, lunge, roll_back, break_free, guard, mend]",
			)(
				s,
			)
			return edit(
				t,
				"skills: [slash_blast, iron_body, charge, ground_slam, war_cry, taunt, toughness, unyielding, bastion]",
				"skills: [slash_blast, iron_body, charge, ground_slam, war_cry, taunt, toughness, unyielding, bastion, rally]",
			)(
				s,
			)
		},
		"skills.yaml": func(s string) string {
			return s + `
  - id: mend
    icon: delapouite/healing
    kind: active
    effect: heal
    shape: {kind: area, radius: 3.75}
    energy: 3
    cooldown: 2s
    length: 1050ms
    power: {base: 2}
    targets: 2
    stages:
      - {at: 0, name: Mend, description: "Heals the caster and the nearest party member."}
  - id: rally
    icon: lorc/muscle-up
    kind: active
    effect: buff
    shape: {kind: area, radius: 0.5}
    energy: 2
    cooldown: 1s
    length: 1050ms
    duration: 2s
    bonus: {physical_attack: {base: 50}}
    stages:
      - {at: 0, name: Rally, description: "Hits harder for a while."}
`
		},
	}
	return worldtest.LoadDataWith(t, withEdits(edits, more))
}

// withEdits is base with more's edits, each made after base's own to its file.
func withEdits(base, more map[string]func(string) string) map[string]func(string) string {
	out := maps.Clone(base)
	for name, edit := range more {
		if first, ok := out[name]; ok {
			out[name] = func(s string) string { return edit(first(s)) }
		} else {
			out[name] = edit
		}
	}
	return out
}

// caster is a level 1 warrior at x with the starter sword, joined through c1, with a point in each skill and full energy.
func caster(x float64) model.Player {
	p := warriorAt(x)
	p.Connection, p.Energy = "c1", 10
	p.Skills = model.Skills{Points: map[string]int{"strike": 1, "second_wind": 1, "mend": 1, "rally": 1}}
	return p
}

// energiesTold is each energy the player's frames told, in order.
func energiesTold(s *worldtest.Sink) []int {
	var out []int
	for _, d := range eventsOf[worldtest.Delta](s) {
		if d.Energy != nil {
			out = append(out, *d.Energy)
		}
	}
	return out
}

func castAsync(inst *instance.Instance, id kernel.CharacterID, skill string) <-chan error {
	return castDuring(inst, id, skill, 0)
}

// castDuring uses the skill as pressed during input seq, and answers once the tick resolves it.
func castDuring(inst *instance.Instance, id kernel.CharacterID, skill string, seq uint32) <-chan error {
	done := make(chan error, 1)
	go func() {
		done <- inst.UseSkill(context.Background(), id, "c1", model.SkillUse{Skill: skill, Root: skill}, seq)
	}()
	return done
}

// stepInput steps the player's input seq, as a client sends its next one after a press, and the tick it takes: the frames then tell the press's spend.
func stepInput(inst *instance.Instance, id kernel.CharacterID, seq uint32) {
	_ = inst.Input(id, seq, sim.Input{}, 0)
	tick(1)
}

// cast uses the skill on the next tick and returns its answer.
func cast(inst *instance.Instance, id kernel.CharacterID, skill string) error {
	done := castAsync(inst, id, skill)
	tick(1)
	return <-done
}

func TestASkillIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name   string
		town   bool
		edit   func(*model.Player)
		before string // a skill used first
		skill  string
		want   error
	}{
		{name: "with no points in it", skill: "throw", want: kernel.ErrSkillNotLearned},
		{name: "when the data doesn't have it", edit: func(p *model.Player) { p.Skills.Points["fireball"] = 3 }, skill: "fireball", want: kernel.ErrSkillNotLearned},
		{name: "when the class can't learn it", edit: func(p *model.Player) { p.Class = "beginner" }, skill: "rally", want: kernel.ErrSkillNotLearned},
		{name: "when it's passive", skill: "second_wind", want: kernel.ErrSkillPassive},
		{name: "when it's passive, in a town", town: true, skill: "second_wind", want: kernel.ErrSkillPassive},
		{name: "during its cooldown", before: "strike", skill: "strike", want: kernel.ErrSkillCoolingDown},
		{name: "short of energy", edit: func(p *model.Player) { p.Energy = 1 }, skill: "strike", want: kernel.ErrNotEnoughEnergy},
		{name: "during its cooldown and short of energy", edit: func(p *model.Player) { p.Energy = 2 }, before: "strike", skill: "strike", want: kernel.ErrSkillCoolingDown},
		{name: "a heal with no one hurt", edit: func(p *model.Player) { p.HP = 1_000_000 }, skill: "mend", want: kernel.ErrHPFull},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				data := skillData(t)
				m := arena(t, time.Hour)
				if tc.town {
					m = worldtest.Town(data)
				}
				inst, stop := worldtest.RunMap(t, data, m, nil, worldtest.Options{})
				defer stop()
				p := caster(spawnZ)
				if tc.town {
					p.X, p.Z = m.PlayerSpawn.X, m.PlayerSpawn.Z
				}
				if tc.edit != nil {
					tc.edit(&p)
				}
				s := join(t, inst, p)
				if tc.before != "" {
					if err := cast(inst, p.ID, tc.before); err != nil {
						t.Fatal(err)
					}
				}
				used, told := len(eventsOf[model.SkillUsed](s)), energiesTold(s)
				if err := cast(inst, p.ID, tc.skill); !errors.Is(err, tc.want) {
					t.Fatalf("err = %v, want %v", err, tc.want)
				}
				if len(eventsOf[model.SkillUsed](s)) != used {
					t.Fatal("a refused skill was used")
				}
				if got := energiesTold(s); !slices.Equal(got, told) {
					t.Fatalf("energy told %v, then %v: a refused skill spent some", told, got)
				}
			})
		})
	}
	t.Run("when dead", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			inst, stop := worldtest.RunMap(
				t,
				skillData(t),
				arena(t, time.Hour),
				nil,
				worldtest.Options{Transfer: &transferRecorder{}},
			)
			defer stop()
			tick(1)
			p := caster(nextToSlime)
			p.HP = 1
			untilDead(t, join(t, inst, p), p.ID) // the slime's hop kills
			if err := cast(inst, p.ID, "mend"); !errors.Is(err, kernel.ErrCharacterDead) {
				t.Fatalf("err = %v, want ErrCharacterDead", err)
			}
		})
	})
	t.Run("through another connection", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			inst, stop := worldtest.RunMap(t, skillData(t), arena(t, time.Hour), nil, worldtest.Options{})
			defer stop()
			p := caster(spawnZ)
			join(t, inst, p)
			done := make(chan error, 1)
			go func() {
				done <- inst.UseSkill(context.Background(), p.ID, "c2", model.SkillUse{Skill: "strike", Root: "strike"}, 0)
			}()
			tick(1)
			if err := <-done; !errors.Is(err, transient.ErrUnavailable) {
				t.Fatalf("err = %v, want ErrUnavailable", err)
			}
		})
	})
}

// crowd is arena with four still slimes in its spawn area.
func crowd(t *testing.T) *gamedata.Map {
	t.Helper()
	m := arena(t, time.Hour)
	m.Spawns[0].Max = 4
	return m
}

// Strike hits the nearest mob in its arc with physical attack × its power; evolved into Crushing Blow at 25 points, it hits three. The map sees it used. It spends its energy at any stage, and its hits gain none.
func TestStrikeHitsWithItsPowerUpToItsTargets(t *testing.T) {
	for _, tc := range []struct {
		points, hits int
	}{
		{1, 1},
		{25, 3},
	} {
		t.Run(fmt.Sprintf("at %d points", tc.points), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				data := skillDataWith(
					t,
					map[string]func(string) string{"mobs.yaml": edit(t, "hp: 34", "hp: 1000000")},
				) // no kill's EXP levels the caster up
				inst, stop := worldtest.RunMap(t, data, crowd(t), nil, worldtest.Options{})
				defer stop()
				tick(1)
				p := caster(nextToSlime)
				p.Skills.Points["strike"] = tc.points
				s := join(t, inst, p)
				watcher := join(t, inst, warriorAt(spawnZ))
				if err := cast(inst, p.ID, "strike"); err != nil {
					t.Fatal(err)
				}
				got := damages(s)
				if len(got) != tc.hits {
					t.Fatalf("%d hits, want %d", len(got), tc.hits)
				}
				hit := map[uint64]bool{}
				for _, d := range got {
					hit[d.Target.Mob] = true
					if d.Source.Player != p.ID || d.Miss ||
						d.Amount <= 24 { // the basic swing's 24, times a power over 1
						t.Fatalf("damage %+v", d)
					}
				}
				if len(hit) != tc.hits {
					t.Fatalf("hit %v; want %d mobs once each", hit, tc.hits)
				}
				stage := map[int]int{1: 0, 25: 2}[tc.points]
				for _, sk := range [][]model.SkillUsed{eventsOf[model.SkillUsed](s), eventsOf[model.SkillUsed](watcher)} {
					if len(sk) != 1 || sk[0].Caster != p.ID || sk[0].Skill != "strike" || sk[0].Stage != stage ||
						sk[0].Aim != 0 {
						t.Fatalf("skills used %+v", sk)
					}
				}
				stepInput(inst, p.ID, 1) // the input after Strike's press
				if got := energiesTold(s); !slices.Equal(got, []int{10, 8}) {
					t.Fatalf("energy told %v, want 10 at the join and 8 once Strike's 2 are spent", got)
				}
				if changed := eventsOf[model.StatsChanged](s); len(changed) != 0 {
					t.Fatalf("stats changed %+v, want none: the energy rides the frame", changed)
				}
			})
		})
	}
}

// Strike's damage is the basic swing's with the attack multiplied by its power.
func TestStrikesPowerMultipliesTheAttack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := skillData(t)
		inst, stop := worldtest.RunMap(t, data, arena(t, time.Hour), nil, worldtest.Options{})
		defer stop()
		tick(1)
		p := caster(nextToSlime)
		s := join(t, inst, p)
		if err := cast(inst, p.ID, "strike"); err != nil {
			t.Fatal(err)
		}
		warrior, _ := data.Class("warrior")
		slime, _ := data.Mob("green_slime")
		attack := model.PlayerAttacker(instance.StatsOf(data, warrior, 1, p.Points, p.Skills, p.Worn, progression.ItemStats{}, worldtest.TickInterval).Derived, gamedata.Physical).
			Times(1.55)
		want := model.Resolve(attack, model.MobDefender(slime), data.StatRules().Hit, worldtest.FixedRoll{V: 0.5})
		if got := damages(s); len(got) != 1 || got[0].Amount != want.Damage {
			t.Fatalf("damages %+v, want %d: physical attack × 1.55", got, want.Damage)
		}
	})
}

// Mend heals the caster and the nearest hurt party member in reach, by magic attack × 2; a member farther than the nearest, and a stranger, are not healed.
func TestAHealMendsTheCasterAndTheNearestPartyMember(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := skillData(t)
		parties := &fakeParties{}
		inst, stop := worldtest.RunMap(t, data, arena(t, time.Hour), nil, worldtest.Options{Parties: parties})
		defer stop()
		a, near, far, stranger := caster(
			30,
		), warriorAt(
			31.5,
		), warriorAt(
			32.8,
		), warriorAt(
			30.6,
		) // past the slime's sight
		parties.parties = [][]kernel.CharacterID{{a.ID, near.ID, far.ID}}
		sinks := map[kernel.CharacterID]*worldtest.Sink{}
		for _, p := range []*model.Player{&a, &near, &far, &stranger} {
			p.HP = 10
			sinks[p.ID] = join(t, inst, *p)
		}
		if err := cast(inst, a.ID, "mend"); err != nil {
			t.Fatal(err)
		}
		warrior, _ := data.Class("warrior")
		heal := int(
			math.Round(
				instance.StatsOf(
					data,
					warrior,
					1,
					a.Points,
					a.Skills,
					a.Worn,
					progression.ItemStats{},
					worldtest.TickInterval,
				).Derived.MagicAttack * 2,
			),
		)
		for _, c := range []struct {
			name string
			id   kernel.CharacterID
			hp   int
		}{{"the caster", a.ID, 10 + heal}, {"the nearest member", near.ID, 10 + heal}, {"a farther member", far.ID, 10}, {"a stranger", stranger.ID, 10}} {
			if v, _ := sinks[c.id].Own(c.id); v.HP != c.hp {
				t.Errorf("%s has %d HP, want %d", c.name, v.HP, c.hp)
			}
		}
		stepInput(inst, a.ID, 1) // the input after Mend's press
		if got := energiesTold(sinks[a.ID]); !slices.Equal(got, []int{10, 7}) {
			t.Fatalf("energy told %v, want Mend's 3 spent", got)
		}
	})
}

// Only the hurt take a heal's places: a member at full HP nearer than the hurt ones takes none, and a caster at full HP leaves theirs to another.
func TestAHealGoesToTheHurtOnly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := skillData(t)
		parties := &fakeParties{}
		inst, stop := worldtest.RunMap(t, data, arena(t, time.Hour), nil, worldtest.Options{Parties: parties})
		defer stop()
		a, full, near, far := caster(30), warriorAt(31.25), warriorAt(31.9), warriorAt(32.8)
		parties.parties = [][]kernel.CharacterID{{a.ID, full.ID, near.ID, far.ID}}
		a.HP, full.HP, near.HP, far.HP = 1_000_000, 1_000_000, 10, 10
		sinks := map[kernel.CharacterID]*worldtest.Sink{}
		for _, p := range []*model.Player{&a, &full, &near, &far} {
			sinks[p.ID] = join(t, inst, *p)
		}
		before, _ := sinks[full.ID].Own(full.ID)
		if err := cast(inst, a.ID, "mend"); err != nil {
			t.Fatal(err)
		}
		warrior, _ := data.Class("warrior")
		heal := int(
			math.Round(
				instance.StatsOf(
					data,
					warrior,
					1,
					a.Points,
					a.Skills,
					a.Worn,
					progression.ItemStats{},
					worldtest.TickInterval,
				).Derived.MagicAttack * 2,
			),
		)
		for _, c := range []struct {
			name string
			id   kernel.CharacterID
			hp   int
		}{{"the member at full HP", full.ID, before.HP}, {"the nearer hurt member", near.ID, 10 + heal}, {"the farther hurt member", far.ID, 10 + heal}} {
			if v, _ := sinks[c.id].Own(c.id); v.HP != c.hp {
				t.Errorf("%s has %d HP, want %d", c.name, v.HP, c.hp)
			}
		}
	})
}

// sheets are the StatsChanged that carry a sheet; regen's carry none.
func sheets(s *worldtest.Sink) []worldtest.TickedStatsChanged {
	var out []worldtest.TickedStatsChanged
	for _, c := range worldtest.TicksStatsChanged(s) {
		if c.Sheet != nil {
			out = append(out, c)
		}
	}
	return out
}

// Rally adds its bonus to the sheet as the skills' share, and the attack hits harder, until it ends 2 s later.
func TestABuffAddsToTheStatsUntilItEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := skillData(t)
		inst, stop := worldtest.RunMap(t, data, arena(t, time.Hour), nil, worldtest.Options{})
		defer stop()
		tick(1)
		p := caster(nextToSlime)
		s := join(t, inst, p)
		if err := cast(inst, p.ID, "rally"); err != nil {
			t.Fatal(err)
		}
		changed := sheets(s)
		if len(changed) != 1 || changed[0].Sheet.DerivedSkills.PhysicalAttack != 50 {
			t.Fatalf("stats changed %+v, want Rally's 50 in the skills' share", changed)
		}
		stepInput(inst, p.ID, 1) // the input after Rally's press
		if got := energiesTold(s); !slices.Equal(got, []int{10, 8}) {
			t.Fatalf("energy told %v, want Rally's 2 spent", got)
		}
		_ = inst.Attack(p.ID, 0, model.EntityRef{}) // it waits for Rally's end
		tick(22)
		if got := damages(s); len(got) != 1 || got[0].Amount <= 24 {
			t.Fatalf("damages %+v, want harder than the basic swing's 24", got)
		}
		tick(40)
		if changed = sheets(s); len(changed) != 2 || changed[1].Sheet.DerivedSkills.PhysicalAttack != 0 {
			t.Fatalf("stats changed %+v, want the sheet without Rally once it ends", changed)
		}
	})
}

func TestBuffsEndAtDeath(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inst, stop := worldtest.RunMap(
			t,
			skillData(t),
			arena(t, time.Hour),
			nil,
			worldtest.Options{Transfer: &transferRecorder{}},
		)
		defer stop()
		tick(1)
		p := caster(nextToSlime)
		p.HP = 1
		s := join(t, inst, p)
		if err := cast(inst, p.ID, "rally"); err != nil {
			t.Fatal(err)
		}
		untilDead(t, s, p.ID) // the slime's hop kills
		if changed := sheets(
			s,
		); len(changed) != 2 || changed[1].Sheet.DerivedSkills.PhysicalAttack != 0 ||
			changed[1].HP != 0 {
			t.Fatalf("stats changed %+v, want the sheet without Rally at death", changed)
		}
	})
}

// A second use while one waits for the turn is refused with its own reason, not as cooling down, so the client gives that key its turn back without a cooldown.
func TestASecondUseWhileOneWaitsIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inst, stop := worldtest.RunMap(t, skillData(t), arena(t, time.Hour), nil, worldtest.Options{})
		defer stop()
		tick(1)
		p := caster(spawnZ)
		join(t, inst, p)
		_ = inst.Attack(p.ID, 0, model.EntityRef{})
		tick(1)
		first := castAsync(inst, p.ID, "strike")
		tick(1)
		if err := cast(inst, p.ID, "rally"); !errors.Is(err, kernel.ErrSkillWaiting) {
			t.Fatalf("Rally while Strike waits: %v, want ErrSkillWaiting", err)
		}
		tick(20)
		if err := <-first; err != nil {
			t.Fatal(err)
		}
	})
}

// A skill use still waiting for its turn when its player leaves hears it won't go.
func TestASkillWaitingForItsTurnIsAnsweredAtALeave(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		inst, stop := worldtest.RunMap(t, skillData(t), arena(t, time.Hour), nil, worldtest.Options{})
		defer stop()
		tick(1)
		p := caster(spawnZ)
		join(t, inst, p)
		_ = inst.Attack(p.ID, 0, model.EntityRef{})
		tick(1)
		done := castAsync(inst, p.ID, "strike")
		tick(1)
		if err := inst.Leave(p.ID, "c1", nil); err != nil {
			t.Fatal(err)
		}
		tick(1)
		if err := <-done; !errors.Is(err, transient.ErrUnavailable) {
			t.Fatalf("waiting Strike answered %v, want unavailable", err)
		}
	})
}

// A skill's cooldown is cut by the caster's cooldown speed and counted in ticks. One used a little before it ends is let through, and the next cooldown counts from the end, so the early use gains nothing.
func TestASkillsCooldown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := skillData(t)
		inst, stop := worldtest.RunMap(t, data, arena(t, time.Hour), nil, worldtest.Options{})
		defer stop()
		p := caster(spawnZ)
		p.Points = model.Points{Spent: gamedata.Stats{INT: 200}} // cooldown speed 0.4 × 207 ÷ 407, about 0.2
		s := join(t, inst, p)
		warrior, _ := data.Class("warrior")
		strike, _ := data.Skill("strike")
		speed := instance.StatsOf(
			data,
			warrior,
			1,
			p.Points,
			p.Skills,
			p.Worn,
			progression.ItemStats{},
			worldtest.TickInterval,
		).Derived.CooldownSpeed
		full := model.SkillCooldownTicks(strike.Stages[0].Cooldown, 0, worldtest.TickInterval)
		cd := model.SkillCooldownTicks(strike.Stages[0].Cooldown, speed, worldtest.TickInterval)
		if cd >= full {
			t.Fatalf("a %d tick cooldown; want cooldown speed to cut its %d", cd, full)
		}
		usedAt := func() uint64 {
			t.Helper()
			for range 2 * cd {
				err := cast(inst, p.ID, "strike")
				if err == nil {
					return s.Last().Tick // the tick that answered it
				}
				if !errors.Is(err, kernel.ErrSkillCoolingDown) {
					t.Fatal(err)
				}
			}
			t.Fatal("never used")
			return 0
		}
		first := usedAt()
		if second := usedAt(); second != first+cd-slack {
			t.Fatalf("used again at tick %d, want %d: %d ticks after, less the slack", second, first+cd-slack, cd)
		}
		if third := usedAt(); third != first+2*cd-slack {
			t.Fatalf(
				"used a third time at tick %d, want %d: the second cooldown counts from the first's end",
				third,
				first+2*cd-slack,
			)
		}
	})
}

// A map change carries when each cooldown and buff ends: Rally, used in town, is still cooling down on the next map, and its buff ends there when its time is up, the time in transit counted.
func TestAMapChangeCarriesCooldownsAndBuffs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := skillData(t)
		tr := &transferRecorder{}
		town, stopTown := worldtest.Run(t, data, nil, worldtest.Options{Transfer: tr})
		defer stopTown()
		next, stopNext := worldtest.RunMap(t, data, arena(t, time.Hour), nil, worldtest.Options{})
		defer stopNext()
		tick(1)
		p := caster(spawnZ)
		at := worldtest.Town(data).Portals[0].At
		p.X, p.Z = at.X, at.Z
		join(t, town, p)
		if err := cast(town, p.ID, "rally"); err != nil {
			t.Fatal(err)
		}
		tick(5)
		_ = town.EnterPortal(context.Background(), p.ID, 0)
		tick(1)
		if moved(tr) != 1 {
			t.Fatal("the portal moved nobody")
		}
		timers := tr.moved[0].Timers
		cooldown, buff := time.Until(timers.Cooldowns["rally"]), timers.Buffs["rally"]
		if left := time.Until(
			buff.Until,
		); cooldown <= 0 || cooldown >= time.Second || left <= time.Second || left >= 2*time.Second ||
			buff.Points != 1 {
			t.Fatalf("carried %+v, want Rally part way through its 1 s cooldown and 2 s buff, at its 1 point", timers)
		}

		s := join(t, next, tr.moved[0])
		if err := cast(next, p.ID, "rally"); !errors.Is(err, kernel.ErrSkillCoolingDown) {
			t.Fatalf("Rally again on the next map: %v, want still cooling down", err)
		}
		ends := int(model.TicksIn(time.Until(buff.Until), worldtest.TickInterval))
		tick(ends - 1)
		if len(sheets(s)) != 0 {
			t.Fatal("the buff ended before its time")
		}
		tick(1)
		if changed := sheets(s); len(changed) != 1 || changed[0].Sheet.DerivedSkills.PhysicalAttack != 0 {
			t.Fatalf("stats changed %+v, want the sheet without Rally once its time is up", changed)
		}
	})
}

// A checkpoint keeps when each running cooldown and buff ends, on the wall clock, with each buff's points; a fresh join counts them on, and a timer that ended meanwhile is gone.
func TestACheckpointKeepsTheSkillTimersAndAFreshJoinCountsThemOn(t *testing.T) {
	t.Run("kept", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			cps := &worldtest.Checkpoints{}
			inst, stop := worldtest.RunMap(t, skillData(t), arena(t, time.Hour), cps, worldtest.Options{})
			defer stop()
			tick(1)
			p := caster(nextToSlime)
			join(t, inst, p)
			if err := cast(inst, p.ID, "rally"); err != nil {
				t.Fatal(err)
			}
			cps.Drain()
			left := make(chan struct{})
			_ = inst.Leave(p.ID, "c1", left)
			<-left
			saved := cps.Drain()
			if len(saved) != 1 {
				t.Fatalf("checkpoints %+v, want the leave's", saved)
			}
			timers := saved[0].Timers
			cooldown, buff := time.Until(timers.Cooldowns["rally"]), timers.Buffs["rally"]
			if cooldown <= 0 || cooldown > time.Second || time.Until(buff.Until) <= time.Second ||
				time.Until(buff.Until) > 2*time.Second ||
				buff.Points != 1 ||
				len(timers.Cooldowns) != 1 {
				t.Fatalf("saved %+v, want only Rally's 1 s cooldown and 2 s buff, at its 1 point", timers)
			}
		})
	})
	t.Run("counted on", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			inst, stop := worldtest.RunMap(t, skillData(t), arena(t, time.Hour), nil, worldtest.Options{})
			defer stop()
			tick(1)
			p := caster(nextToSlime)
			now := time.Now()
			p.Timers = model.SkillTimers{
				Cooldowns: map[string]time.Time{
					"rally":  now.Add(500 * time.Millisecond),
					"strike": now.Add(-time.Second),
				},
				Buffs: map[string]model.BuffTimer{"rally": {Until: now.Add(time.Second), Points: 1}},
			}
			s := join(t, inst, p)
			if err := cast(inst, p.ID, "rally"); !errors.Is(err, kernel.ErrSkillCoolingDown) {
				t.Fatalf("Rally after the join: %v, want still cooling down", err)
			}
			if err := cast(inst, p.ID, "strike"); err != nil {
				t.Fatalf("Strike, whose cooldown ended before the join: %v", err)
			}
			tick(15)
			if len(sheets(s)) != 0 {
				t.Fatal("the buff ended before its time")
			}
			tick(10)
			if changed := sheets(s); len(changed) != 1 || changed[0].Sheet.DerivedSkills.PhysicalAttack != 0 {
				t.Fatalf("stats changed %+v, want the sheet without Rally once its second is up", changed)
			}
		})
	})
}

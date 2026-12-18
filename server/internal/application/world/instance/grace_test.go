package instance_test

import (
	"context"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/instance"
	"finga/internal/application/world/worldtest"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/sim"
	model "finga/internal/model/world"
)

// fight is a match run to its first round, with what it reported.
type fight struct {
	inst    *instance.Instance
	sinks   map[kernel.CharacterID]*worldtest.Sink
	results *worldtest.Results
	moves   *worldtest.Moves
	cps     *worldtest.Checkpoints
	parties *fakeParties
	grace   time.Duration
}

// fightOf runs spec, with ps joined, to its first round.
func fightOf(t *testing.T, data *gamedata.Data, spec model.MatchSpec, ps ...model.Player) (fight, func()) {
	t.Helper()
	mode, _ := data.PvpMode(spec.Mode)
	f := fight{
		results: &worldtest.Results{},
		moves:   &worldtest.Moves{},
		cps:     &worldtest.Checkpoints{},
		parties: &fakeParties{},
		grace:   mode.Reconnect,
	}
	var stop func()
	f.inst, stop = worldtest.RunMatch(
		t,
		data,
		spec,
		f.cps,
		worldtest.Options{Results: f.results, Transfer: f.moves, Parties: f.parties},
	)
	f.sinks = joinAll(t, f.inst, ps...)
	sleep(data.Pvp().Rounds.Prep + data.Pvp().Rounds.Countdown + worldtest.TickInterval)
	return f, stop
}

// holdOf holds p's place through their connection's drop.
func holdOf(t *testing.T, inst *instance.Instance, p model.Player) {
	t.Helper()
	if held, err := inst.Hold(context.Background(), p.ID, p.Connection); err != nil || !held {
		t.Fatalf("holding %s: %v, %v; want held", p.Name, held, err)
	}
}

// listed is id as the last MatchState s heard lists them.
func listed(t *testing.T, s *worldtest.Sink, id kernel.CharacterID) model.MatchFighter {
	t.Helper()
	st := s.Of[model.MatchState]()
	for _, side := range st[len(st)-1].Sides {
		for _, f := range side {
			if f.ID == id {
				return f
			}
		}
	}
	t.Fatalf("the last MatchState doesn't list %v", id)
	return model.MatchFighter{}
}

// gone reports whether the match took id off: dropped, a bot in their place.
func (f fight) gone(id kernel.CharacterID) bool { return slices.Contains(f.moves.Drops(), id) }

// lastSaved is id's last checkpoint.
func (f fight) lastSaved(t *testing.T, id kernel.CharacterID) model.Checkpoint {
	t.Helper()
	saved := slices.DeleteFunc(f.cps.Drain(), func(cp model.Checkpoint) bool { return cp.ID != id })
	if len(saved) == 0 {
		t.Fatalf("no checkpoint of %v", id)
	}
	return saved[len(saved)-1]
}

// A fighter whose connection drops keeps their place: their body stands, sent nothing and steering by no keys, and takes hits as anyone's; their side hears them away, with no bot in their place. Back within the grace on a new connection, they're on the body as it stands, steering it from that connection's first input, their party told them again, and the match runs on past where the grace would have ended.
func TestADroppedFightersBodyIsHeldTillTheyReturn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		ayla, robin := fighterFrom(t, data, "Ayla"), fighterFrom(t, data, "Robin")
		f, stop := fightOf(
			t,
			data,
			duel(model.Fighter{Character: ayla.ID}, model.Fighter{Character: robin.ID}),
			ayla,
			robin,
		)
		defer stop()
		as, rs := f.sinks[ayla.ID], f.sinks[robin.ID]
		robinAt, _ := rs.Own(robin.ID)
		seq := walkTo(f.inst, as, ayla.ID, 0, robinAt.State.Z-1.2, 0.2)
		_ = f.inst.Input(ayla.ID, seq+1, sim.Input{Up: true}, 0) // a key held as the connection drops
		holdOf(t, f.inst, ayla)
		heard := len(as.All())
		stood, _ := rs.Own(ayla.ID)
		sleep(time.Second)
		if body, _ := rs.Own(ayla.ID); math.Abs(body.State.Z-stood.State.Z) > 0.01 {
			t.Fatalf("the held body went from z %.2f to %.2f, want it standing", stood.State.Z, body.State.Z)
		}
		if l := listed(t, rs, ayla.ID); !l.Away || l.Bot {
			t.Fatalf("Robin's match lists Ayla %+v, want her away and no bot", l)
		}
		for range 200 {
			if body, _ := rs.Own(ayla.ID); body.HP < body.MaxHP {
				break
			}
			_ = f.inst.Attack(robin.ID, math.Pi, model.EntityRef{Player: ayla.ID})
			sleep(worldtest.TickInterval)
		}
		sleep(time.Second) // Robin's blow over
		body, _ := rs.Own(ayla.ID)
		if body.HP >= body.MaxHP {
			t.Fatalf("Ayla %d/%d, want her held body hurt", body.HP, body.MaxHP)
		}
		if n := len(as.All()); n != heard {
			t.Fatalf("the dropped connection was sent %d more, want none", n-heard)
		}
		told := len(f.parties.updated())
		back := &worldtest.Sink{}
		v, err := f.inst.Rejoin(context.Background(), ayla.ID, "c-Ayla-again", back)
		if err != nil || v.MapID != "ring" || v.HP != body.HP || v.MaxHP != body.MaxHP {
			t.Fatalf("the return %+v, %v; want her on the ring at %d/%d", v, err, body.HP, body.MaxHP)
		}
		sleep(worldtest.TickInterval)
		if l := listed(t, rs, ayla.ID); l.Away {
			t.Fatalf("Robin's match lists Ayla %+v, want her back", l)
		}
		if !slices.ContainsFunc(f.parties.updated()[told:], func(u model.MemberUpdate) bool {
			return u.ID == ayla.ID && u.MapID == "ring" && u.HP == body.HP
		}) {
			t.Fatal("her party wasn't told her again on her return")
		}
		if back.Starts() != 1 || as.Starts() != 1 {
			t.Fatalf("the join and the return opened %d and %d deliveries, want one each", as.Starts(), back.Starts())
		}
		if len(back.Of[model.Snapshot]()) != 1 ||
			!slices.ContainsFunc(
				back.Of[model.StatsChanged](),
				func(c model.StatsChanged) bool { return c.Timers != nil },
			) {
			t.Fatal("the new connection wasn't sent the map and her timers")
		}
		if d := back.Deltas(); len(d) == 0 || d[0].Energy == nil || *d[0].Energy != v.Energy {
			t.Fatal("the new connection's first frame didn't tell her energy")
		}
		if bars := back.Of[model.ArenaBar](); len(bars) != 0 {
			t.Fatalf("the new connection was sent bars %+v, want none for a fighter wearing no build", bars)
		}
		own, ok := back.Own(ayla.ID)
		if !ok || own.HP != body.HP || math.Abs(own.State.Z-body.State.Z) > 0.01 {
			t.Fatalf("the new connection sees Ayla %+v, want her body as it stood, %+v", own, body)
		}
		worldtest.Walk(f.inst, ayla.ID, 0, sim.Input{Down: true}, 10)
		if moved, _ := back.Own(ayla.ID); moved.State.Z >= own.State.Z-0.5 {
			t.Fatalf(
				"Ayla at z %.2f from %.2f, want her new connection's inputs walking her south",
				moved.State.Z,
				own.State.Z,
			)
		}
		sleep(f.grace)
		if f.gone(ayla.ID) || len(f.results.All()) != 0 {
			t.Fatalf("drops %v, outcomes %+v; want the match running on with Ayla", f.moves.Drops(), f.results.All())
		}
	})
}

// A fighter back from a drop wears the arena bar they wore, and the new connection is told it.
func TestAReturnIsToldTheArenaBarWorn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		ayla, robin := fighterFrom(t, data, "Ayla"), fighterFrom(t, data, "Robin")
		inst, stop := worldtest.RunMatch(
			t,
			data,
			duel(model.Fighter{Character: ayla.ID}, model.Fighter{Character: robin.ID}),
			nil,
			worldtest.Options{},
		)
		defer stop()
		joinAll(t, inst, ayla, robin)
		build := model.Build{Bar: arenaBar("strike", "war_cry"), Traits: map[string]string{}, Revision: 1}
		if err := inst.SetBuild(context.Background(), ayla.ID, build); err != nil {
			t.Fatal(err)
		}
		sleep(data.Pvp().Rounds.Prep + data.Pvp().Rounds.Countdown + worldtest.TickInterval)
		holdOf(t, inst, ayla)
		back := &worldtest.Sink{}
		if _, err := inst.Rejoin(context.Background(), ayla.ID, "c-Ayla-again", back); err != nil {
			t.Fatal(err)
		}
		sleep(worldtest.TickInterval)
		if bars := back.Of[model.ArenaBar](); len(bars) != 1 || !slices.Equal(bars[0].Bar, build.Bar) {
			t.Fatalf("the new connection was sent bars %+v, want her build's", bars)
		}
		ayla.Connection = "c-Ayla-again"
		if err := fromKey(inst, ayla, "slash_blast"); !errors.Is(err, kernel.ErrNotOnArenaBar) {
			t.Fatalf("a skill off her arena bar: %v, want it refused", err)
		}
	})
}

// A held body steps on no keys, those its connection sent before the drop that come after it too: a skill's hit still to land as it drops, an attack queued behind it and a skill waiting its turn never go, and a walk, a basic attack and a skill do nothing, each skill told its connection is gone.
func TestAHeldBodyStepsOnNoLateKeys(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadDataWith(t, map[string]func(string) string{"skills.yaml": func(s string) string {
			return strings.Replace(
				s,
				"    power: {base: 1.4, per_point: 0.04}",
				"    hit: 0.4\n    power: {base: 1.4, per_point: 0.04}",
				1,
			) // Slash Blast lands 400 ms into its swing
		}})
		ayla, robin := fighterFrom(t, data, "Ayla"), fighterFrom(t, data, "Robin")
		f, stop := fightOf(
			t,
			data,
			duel(model.Fighter{Character: ayla.ID}, model.Fighter{Character: robin.ID}),
			ayla,
			robin,
		)
		defer stop()
		ctx := context.Background()
		as, rs := f.sinks[ayla.ID], f.sinks[robin.ID]
		robinAt, _ := rs.Own(robin.ID)
		lock := model.EntityRef{Player: robin.ID}
		seq := walkTo(f.inst, as, ayla.ID, 0, robinAt.State.Z-1.2, 0.2)
		if err := f.inst.UseSkill(
			ctx,
			ayla.ID,
			ayla.Connection,
			model.SkillUse{Skill: "slash_blast", Root: "slash_blast", Target: lock},
			seq,
		); err != nil {
			t.Fatal(err)
		}
		_ = f.inst.Attack(ayla.ID, 0, lock) // queued till Slash Blast's cancel point
		waiting := make(chan error, 1)
		go func() {
			waiting <- f.inst.UseSkill(ctx, ayla.ID, ayla.Connection, model.SkillUse{Skill: "war_cry", Root: "war_cry"}, seq)
		}()
		seq = worldtest.Walk(f.inst, ayla.ID, seq, sim.Input{}, 1)
		holdOf(t, f.inst, ayla)
		if err := <-waiting; !errors.Is(err, instance.ErrSinkClosed) {
			t.Fatalf("a skill waiting its turn as the connection drops: %v, want ErrSinkClosed", err)
		}
		sleep(time.Second)
		if hits := hitsOn(rs, robin.ID); len(hits) != 0 {
			t.Fatalf("Robin took %+v, want Slash Blast's hit and the queued attack gone with the connection", hits)
		}
		stood, _ := rs.Own(ayla.ID)
		for range 10 {
			seq++
			_ = f.inst.Input(ayla.ID, seq, sim.Input{Up: true}, 0)
			_ = f.inst.Attack(ayla.ID, 0, lock)
			sleep(worldtest.TickInterval)
		}
		if err := f.inst.UseSkill(
			ctx,
			ayla.ID,
			ayla.Connection,
			model.SkillUse{Skill: "war_cry", Root: "war_cry"},
			seq,
		); !errors.Is(
			err,
			instance.ErrSinkClosed,
		) {
			t.Fatalf("a skill pressed on the held body: %v, want ErrSinkClosed", err)
		}
		sleep(time.Second)
		if body, _ := rs.Own(ayla.ID); math.Abs(body.State.Z-stood.State.Z) > 0.01 {
			t.Fatalf("the held body went from z %.2f to %.2f, want it standing", stood.State.Z, body.State.Z)
		}
		if hits := hitsOn(rs, robin.ID); len(hits) != 0 {
			t.Fatalf("Robin took %+v from the held body, want nothing", hits)
		}
	})
}

// Past the grace a held fighter has left, as one who logs out: in 1v1 the other side wins, and they're saved where they came from, which their next login lands on; in 3v3 a bot takes their body as it stands then.
func TestAFighterHeldPastTheGraceHasLeft(t *testing.T) {
	t.Run("1v1", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			data := worldtest.LoadData(t)
			ayla, robin := fighterFrom(t, data, "Ayla"), fighterFrom(t, data, "Robin")
			f, stop := fightOf(
				t,
				data,
				duel(model.Fighter{Character: ayla.ID}, model.Fighter{Character: robin.ID}),
				ayla,
				robin,
			)
			defer stop()
			holdOf(t, f.inst, ayla)
			sleep(f.grace - 2*worldtest.TickInterval)
			if f.gone(ayla.ID) || len(f.results.All()) != 0 {
				t.Fatalf("drops %v, outcomes %+v before the grace ran out; want none", f.moves.Drops(), f.results.All())
			}
			sleep(4 * worldtest.TickInterval)
			if got := f.results.All(); !f.gone(ayla.ID) || len(got) != 1 || got[0].Winner != 2 ||
				!got[0].Sides[0][0].Left ||
				!got[0].Sides[0][0].Away ||
				got[0].Sides[1][0].Away {
				t.Fatalf(
					"drops %v, outcomes %+v; want Ayla dropped, away at the end, and Robin's win, there for it",
					f.moves.Drops(),
					got,
				)
			}
			if cp := f.lastSaved(t, ayla.ID); cp.MapID != worldtest.Town(data).ID {
				t.Fatalf("Ayla saved on %s, want where she came from", cp.MapID)
			}
			if _, err := f.inst.Rejoin(
				context.Background(),
				ayla.ID,
				"c-Ayla-again",
				&worldtest.Sink{},
			); !errors.Is(
				err,
				kernel.ErrPvpNotInMatch,
			) {
				t.Fatalf("Ayla back past the grace: %v, want ErrNotInMatch", err)
			}
		})
	})
	t.Run("3v3", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			data := worldtest.LoadData(t)
			ayla, bea, robin := fighterFrom(t, data, "Ayla"), fighterFrom(t, data, "Bea"), fighterFrom(t, data, "Robin")
			f, stop := fightOf(
				t,
				data,
				team(
					[2][]model.Fighter{{{Character: ayla.ID}, {Character: bea.ID}}, {{Character: robin.ID}}},
					"novice",
				),
				ayla,
				bea,
				robin,
			)
			defer stop()
			holdOf(t, f.inst, ayla)
			sleep(f.grace - 2*worldtest.TickInterval)
			if l := listed(t, f.sinks[robin.ID], ayla.ID); !l.Away {
				t.Fatalf("Robin's match lists Ayla %+v near the grace's end, want her held", l)
			}
			sleep(4 * worldtest.TickInterval)
			st := f.sinks[robin.ID].Of[model.MatchState]()
			if last := st[len(st)-1]; last.Sides[0][0].ID == ayla.ID || !last.Sides[0][0].Bot ||
				last.Sides[0][0].Name != "Ayla" {
				t.Fatalf("side 1 %+v past the grace; want a bot in Ayla's place", last.Sides[0])
			}
		})
	})
}

// A second drop in the same match has a grace of its own, from the drop.
func TestASecondDropHasAFreshGrace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		ayla, robin := fighterFrom(t, data, "Ayla"), fighterFrom(t, data, "Robin")
		f, stop := fightOf(
			t,
			data,
			duel(model.Fighter{Character: ayla.ID}, model.Fighter{Character: robin.ID}),
			ayla,
			robin,
		)
		defer stop()
		holdOf(t, f.inst, ayla)
		sleep(f.grace * 3 / 4)
		if _, err := f.inst.Rejoin(context.Background(), ayla.ID, "c-Ayla-again", &worldtest.Sink{}); err != nil {
			t.Fatal(err)
		}
		ayla.Connection = "c-Ayla-again"
		holdOf(t, f.inst, ayla)
		sleep(f.grace * 3 / 4)
		if f.gone(ayla.ID) {
			t.Fatal("Ayla dropped by her first grace's end, want her second running")
		}
		sleep(f.grace / 4)
		if !f.gone(ayla.ID) {
			t.Fatal("Ayla still held past her second grace")
		}
	})
}

// A return whose connection goes too before it's on the body holds the place again, to the grace's first end: failed returns buy no time.
func TestAFailedReturnKeepsTheGracesEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		ayla, robin := fighterFrom(t, data, "Ayla"), fighterFrom(t, data, "Robin")
		f, stop := fightOf(
			t,
			data,
			duel(model.Fighter{Character: ayla.ID}, model.Fighter{Character: robin.ID}),
			ayla,
			robin,
		)
		defer stop()
		holdOf(t, f.inst, ayla)
		sleep(f.grace * 3 / 4)
		closed := &worldtest.Sink{}
		closed.Refuse()
		if _, err := f.inst.Rejoin(
			context.Background(),
			ayla.ID,
			"c-Ayla-again",
			closed,
		); !errors.Is(
			err,
			instance.ErrSinkClosed,
		) {
			t.Fatalf("a return on a closed connection: %v, want ErrSinkClosed", err)
		}
		sleep(worldtest.TickInterval)
		if l := listed(t, f.sinks[robin.ID], ayla.ID); !l.Away || f.gone(ayla.ID) {
			t.Fatalf("Robin's match lists Ayla %+v, dropped %v; want her still held", l, f.gone(ayla.ID))
		}
		sleep(f.grace / 4)
		if !f.gone(ayla.ID) {
			t.Fatal("Ayla still held past her grace's first end")
		}
	})
}

// A match that ends while a fighter's place is held rates them by its result, never as a leaver, and says they were away for its end; they're saved where they came from, which their next login lands on, and handed nowhere.
func TestAMatchEndingInTheGraceRatesTheHeldFighterByItsResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		ayla, robin := fighterFrom(t, data, "Ayla"), fighterFrom(t, data, "Robin")
		f, stop := fightOf(
			t,
			data,
			duel(model.Fighter{Character: ayla.ID}, model.Fighter{Character: robin.ID}),
			ayla,
			robin,
		)
		defer stop()
		holdOf(t, f.inst, ayla)
		if err := f.inst.Forfeit(context.Background(), robin.ID, robin.Connection); err != nil {
			t.Fatal(err)
		}
		sleep(data.Pvp().Result + 2*worldtest.TickInterval)
		if got := f.results.All(); len(got) != 1 || got[0].Winner != 1 || got[0].Sides[0][0].Left ||
			!got[0].Sides[0][0].Away {
			t.Fatalf("outcomes %+v, want Ayla's win, her not a leaver but away for it", got)
		}
		if !f.gone(ayla.ID) ||
			slices.ContainsFunc(f.moves.All(), func(m worldtest.Move) bool { return m.Player.ID == ayla.ID }) {
			t.Fatalf(
				"drops %v, hand-offs %+v; want Ayla dropped as the match closed, handed nowhere",
				f.moves.Drops(),
				f.moves.All(),
			)
		}
		if cp := f.lastSaved(t, ayla.ID); cp.MapID != worldtest.Town(data).ID {
			t.Fatalf("Ayla saved on %s, want where she came from", cp.MapID)
		}
	})
}

// reconnectLine is a mode's reconnect in pvp.yaml.
var reconnectLine = regexp.MustCompile(`reconnect: \w+`)

// The match holds no place off a match, for another connection, in a mode with no grace, or once its outcome shows; there a drop is a leave. Off a match, or with the outcome showing, a return finds no place either: it's a plain join.
func TestAPlaceIsHeldOnlyInAMatchUnderWay(t *testing.T) {
	for _, tc := range []struct {
		name     string
		data     func(t testing.TB) *gamedata.Data
		run      func(t *testing.T, data *gamedata.Data, ayla, robin model.Player) (*instance.Instance, model.Player, func())
		noReturn bool
	}{
		{"off a match", worldtest.LoadData, func(t *testing.T, data *gamedata.Data, ayla, _ model.Player) (*instance.Instance, model.Player, func()) {
			inst, stop := worldtest.Run(t, data, nil, worldtest.Options{})
			if err := inst.Join(context.Background(), ayla, &worldtest.Sink{}); err != nil {
				t.Fatal(err)
			}
			return inst, ayla, stop
		}, true},
		{"another connection", worldtest.LoadData, func(t *testing.T, data *gamedata.Data, ayla, robin model.Player) (*instance.Instance, model.Player, func()) {
			f, stop := fightOf(t, data, duel(model.Fighter{Character: ayla.ID}, model.Fighter{Character: robin.ID}), ayla, robin)
			ayla.Connection = "c-someone-else"
			return f.inst, ayla, stop
		}, false},
		{"a mode with no grace", func(t testing.TB) *gamedata.Data {
			return worldtest.LoadDataWith(t, map[string]func(string) string{"pvp.yaml": func(s string) string {
				if !reconnectLine.MatchString(s) {
					t.Fatal("no reconnect in pvp.yaml")
				}
				return reconnectLine.ReplaceAllString(s, "reconnect: 0s")
			}})
		}, func(t *testing.T, data *gamedata.Data, ayla, robin model.Player) (*instance.Instance, model.Player, func()) {
			f, stop := fightOf(t, data, duel(model.Fighter{Character: ayla.ID}, model.Fighter{Character: robin.ID}), ayla, robin)
			return f.inst, ayla, stop
		}, false},
		{"the outcome showing", worldtest.LoadData, func(t *testing.T, data *gamedata.Data, ayla, robin model.Player) (*instance.Instance, model.Player, func()) {
			f, stop := fightOf(t, data, duel(model.Fighter{Character: ayla.ID}, model.Fighter{Character: robin.ID}), ayla, robin)
			if err := f.inst.Forfeit(context.Background(), robin.ID, robin.Connection); err != nil {
				t.Fatal(err)
			}
			return f.inst, ayla, stop
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				data := tc.data(t)
				ayla, robin := fighterFrom(t, data, "Ayla"), fighterFrom(t, data, "Robin")
				inst, ayla, stop := tc.run(t, data, ayla, robin)
				defer stop()
				if held, err := inst.Hold(context.Background(), ayla.ID, ayla.Connection); err != nil || held {
					t.Fatalf("holding Ayla: %v, %v; want no place held", held, err)
				}
				if _, err := inst.Rejoin(
					context.Background(),
					ayla.ID,
					"c-Ayla-again",
					&worldtest.Sink{},
				); tc.noReturn &&
					!errors.Is(err, kernel.ErrPvpNotInMatch) {
					t.Fatalf("Ayla's return: %v, want ErrNotInMatch", err)
				}
			})
		})
	}
}

// A held fighter whose match ends within their grace, and who reloads, is refused a rejoin and taken off by the plain join: when their grace ends the world drops nobody, and its task goes on.
func TestAHeldFighterWhoLeftInTheResultDoesNotEndTheWorldAtTheGracesEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		ayla, robin := fighterFrom(t, data, "Ayla"), fighterFrom(t, data, "Robin")
		f, stop := fightOf(
			t,
			data,
			duel(model.Fighter{Character: ayla.ID}, model.Fighter{Character: robin.ID}),
			ayla,
			robin,
		)
		defer stop()
		holdOf(t, f.inst, ayla)
		sleep(11 * time.Second)
		if err := f.inst.Forfeit(context.Background(), robin.ID, robin.Connection); err != nil {
			t.Fatal(err)
		}
		sleep(time.Second)
		if _, err := f.inst.Rejoin(
			context.Background(),
			ayla.ID,
			"c-Ayla-again",
			&worldtest.Sink{},
		); !errors.Is(
			err,
			kernel.ErrPvpNotInMatch,
		) {
			t.Fatalf("rejoin in the result: %v, want ErrNotInMatch", err)
		}
		done := make(chan struct{})
		if err := f.inst.Leave(ayla.ID, ayla.Connection, done); err != nil { // the plain join's takeOff
			t.Fatal(err)
		}
		if err := f.inst.Wait(context.Background(), done); err != nil {
			t.Fatal(err)
		}
		sleep(f.grace) // a panic in the world's task, at the grace's end, takes the test down
	})
}

// A fighter who returns within the grace and leaves on the same tick or the next goes out to the others as removed, as one who leaves with no rejoin does: a ghost of them must not stay on a screen, nor a body in a cell.
func TestAFighterWhoRejoinsAndLeavesIsRemovedFromTheOthers(t *testing.T) {
	for _, sameTick := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			data := worldtest.LoadData(t)
			ayla, robin := fighterFrom(t, data, "Ayla"), fighterFrom(t, data, "Robin")
			f, stop := fightOf(
				t,
				data,
				duel(model.Fighter{Character: ayla.ID}, model.Fighter{Character: robin.ID}),
				ayla,
				robin,
			)
			defer stop()
			rs := f.sinks[robin.ID]
			holdOf(t, f.inst, ayla)
			sleep(time.Second)
			back := &worldtest.Sink{}
			done := make(chan error, 1)
			go func() {
				_, err := f.inst.Rejoin(context.Background(), ayla.ID, "c-Ayla-again", back)
				done <- err
			}()
			synctest.Wait() // the rejoin is in the inbox, waiting for the tick
			if !sameTick {
				sleep(worldtest.TickInterval)
			}
			_ = f.inst.Leave(ayla.ID, "c-Ayla-again", nil)
			sleep(5 * worldtest.TickInterval)
			if err := <-done; err != nil {
				t.Fatalf("rejoin: %v", err)
			}
			removed := false
			for _, d := range rs.Deltas() {
				if slices.Contains(d.Removed, ayla.ID) || slices.Contains(d.Unseen.Players, ayla.ID) {
					removed = true
				}
			}
			if !removed {
				t.Errorf("same tick %v: Robin never told Ayla left; a ghost stays on his screen", sameTick)
			}
		})
	}
}

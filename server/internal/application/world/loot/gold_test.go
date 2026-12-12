package loot_test

import (
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"finga/internal/application/world/loot"
	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
)

// A level 7 slime and an elite of level 3, which at a roll of 0.5 pay the rates' middle: 2 and 5 gold a level.
var (
	slime7  = gamedata.Mob{ID: "green_slime", Level: 7}
	elite3  = gamedata.Mob{ID: "elite_slime", Level: 3, Elite: true}
	king    = gamedata.Mob{ID: "king_slime", Level: 6, Boss: true}
	middle  = worldtest.FixedRoll{V: 0.5}
	goldOf  = func(c model.GrantCall) []int64 { return goldLines(c.Drops) }
	paidOut = credits
)

func goldLines(drops []model.Grant) []int64 {
	var out []int64
	for _, d := range drops {
		if d.Template == "" {
			out = append(out, d.Gold)
		}
	}
	return out
}

// credits answers each gold line as the item module does: added, the wallet moved by it, the balance running on from start; an item is added too.
func credits(start int64) answer {
	var mu sync.Mutex // the workers answer at once
	return func(n int, c model.GrantCall) (model.Granted, error) {
		mu.Lock()
		defer mu.Unlock()
		out := model.Granted{Added: model.Inventory{Revision: uint64(n)}}
		for _, d := range c.Drops {
			o := model.GrantOutcome{Kind: model.GrantAdded}
			if d.Template == "" {
				start += d.Gold
				o.Wallet = &model.Wallet{Balance: start, Delta: d.Gold}
			}
			out.Outcomes = append(out.Outcomes, o)
		}
		return out, nil
	}
}

func walletsIn(settled []loot.Settled) []model.WalletChanged {
	var out []model.WalletChanged
	for _, s := range settled {
		out = append(out, s.Wallet...)
	}
	return out
}

// A kill by one player pays them its gold in a call of its own, no pouch and no take, and tells them the wallet.
func TestAKillPaysItsGoldAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		items := &grants{answers: []answer{paidOut(100)}}
		s := sceneWith(t, items, options{roll: middle})
		ayla := owner("Ayla")
		kill := solo(slime7, ayla)
		kill.MobID = 7
		s.g.Gold(kill)
		synctest.Wait()
		calls := items.made()
		if len(calls) != 1 || !slices.Equal(goldOf(calls[0]), []int64{14}) || calls[0].Drops[0].GoldCause != "drop" ||
			calls[0].Character != ayla.ID ||
			calls[0].Account != ayla.Account {
			t.Fatalf("calls %+v; want one with ayla's 14 gold, a normal slime's 2 a level", calls)
		}
		got := walletsIn(s.step())
		if len(got) != 1 || got[0].Balance != 114 || got[0].Delta != 14 || got[0].Cause != "drop" || got[0].Mob != 7 {
			t.Fatalf("wallet events %+v; want 14 more, 114 in all, for a drop of mob 7", got)
		}
		s.g.Gold(solo(elite3, ayla))
		synctest.Wait()
		if calls := items.made(); len(calls) != 2 || !slices.Equal(goldOf(calls[1]), []int64{15}) {
			t.Fatalf("calls %+v; want an elite's 5 a level, 15", calls)
		}
		if len(s.g.Views(ayla.ID)) != 0 {
			t.Fatal("gold left a pouch")
		}
	})
}

// A party splits the kill's gold evenly among its eligible members, the remainder to the killer; each share is a grant of its own owner's, under a key of its own.
func TestAPartySplitsAKillsGoldAndTheKillerKeepsTheRemainder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		items := &grants{answers: []answer{paidOut(0)}}
		s := sceneWith(t, items, options{roll: middle})
		ayla, bo, cy := owner("Ayla"), owner("Bo"), owner("Cy")
		s.g.Gold(partyKill(slime7, bo, partyOf("p1", ayla, bo, cy), ayla, bo, cy))
		synctest.Wait()
		paid := map[string]int64{}
		keys := map[string]bool{}
		for _, c := range items.made() {
			paid[c.Character.String()] += goldOf(c)[0]
			keys[c.Drops[0].Key.String()] = true
		}
		want := map[string]int64{ayla.ID.String(): 4, bo.ID.String(): 6, cy.ID.String(): 4}
		if len(items.made()) != 3 || len(keys) != 3 || paid[ayla.ID.String()] != want[ayla.ID.String()] ||
			paid[bo.ID.String()] != want[bo.ID.String()] ||
			paid[cy.ID.String()] != want[cy.ID.String()] {
			t.Fatalf(
				"paid %v in %d calls under %d keys; want 4, 6 for the killer Bo, 4 of the 14",
				paid,
				len(items.made()),
				len(keys),
			)
		}
	})
}

// The spread rolls a kill's gold either side of its middle: a roll of 0 pays the least, 1 the most, never less than one.
func TestAKillsGoldIsRolledWithinItsSpread(t *testing.T) {
	spread := worldtest.LoadData(t).Economy().Gold.KillSpread
	for _, tt := range []struct {
		roll float64
		mob  gamedata.Mob
		want int64
	}{
		{0, slime7, int64(float64(14)*(1-spread) + 0.5)},
		{1, slime7, int64(float64(14)*(1+spread) + 0.5)},
		{0, gamedata.Mob{ID: "slime", Level: 0}, 1},
	} {
		synctest.Test(t, func(t *testing.T) {
			items := &grants{answers: []answer{paidOut(0)}}
			s := sceneWith(t, items, options{roll: worldtest.FixedRoll{V: tt.roll}})
			s.g.Gold(solo(tt.mob, owner("Ayla")))
			synctest.Wait()
			if calls := items.made(); len(calls) != 1 || goldOf(calls[0])[0] != tt.want {
				t.Fatalf("a roll of %v paid %+v; want %d", tt.roll, calls, tt.want)
			}
		})
	}
}

// With a call in flight, the next kills' gold waits and goes together in the next: one call in flight per owner, the shares each under its own key.
func TestGoldThatComesDueMeanwhileGoesInTheNextCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		items := &grants{answers: []answer{paidOut(0)}, gate: make(chan struct{})}
		s := sceneWith(t, items, options{roll: middle})
		ayla := owner("Ayla")
		s.g.Gold(solo(slime7, ayla))
		s.g.Gold(solo(slime7, ayla))
		s.g.Gold(solo(elite3, ayla))
		synctest.Wait()
		if got := len(items.made()); got != 1 {
			t.Fatalf("%d calls in flight; want one", got)
		}
		close(items.gate)
		synctest.Wait()
		s.step()
		s.step()
		calls := items.made()
		if len(calls) != 2 || !slices.Equal(goldOf(calls[0]), []int64{14}) ||
			!slices.Equal(goldOf(calls[1]), []int64{14, 15}) ||
			!slices.Equal(s.batches.sizes, []int{1, 2}) {
			t.Fatalf(
				"calls %+v, batches %v; want the first share, then the two that came due together",
				calls,
				s.batches.sizes,
			)
		}
	})
}

// A gold line rides a take's call, so a take costs no second call.
func TestGoldRidesATakesCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		items := &grants{answers: []answer{credits(0)}, gate: make(chan struct{})}
		s := sceneWith(t, items, options{roll: worldtest.FixedRoll{V: 0}})
		ayla := owner("Ayla")
		s.g.Roll(solo(slime, ayla)) // a pouch of gels, at a roll of 0
		s.g.Gold(solo(slime7, ayla))
		synctest.Wait()
		close(items.gate)
		synctest.Wait()
		s.step()
		a := s.take(ayla, all(s.only(ayla))...)
		synctest.Wait()
		s.step()
		calls := items.made()
		if len(calls) != 2 || !a.done || calls[1].Drops[0].Template != "slime_gel" {
			t.Fatalf("calls %+v; want the gold's call, then the take's", calls)
		}
	})
}

// A call that gets no answer asks again for the gold under the same key, once the interval has passed, and the wallet is told once.
func TestUnansweredGoldIsAskedAgainUnderItsKey(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		items := &grants{answers: []answer{down, down, paidOut(0)}}
		s := sceneWith(t, items, options{roll: middle})
		ayla := owner("Ayla")
		s.g.Gold(solo(slime7, ayla))
		synctest.Wait()
		settled := s.until(s.tick + s.retry + 3)
		calls := items.made()
		if len(calls) != 3 || calls[0].Drops[0].Key != calls[2].Drops[0].Key ||
			!slices.Equal(goldOf(calls[2]), []int64{14}) {
			t.Fatalf("calls %+v; want the gold asked again under its key", calls)
		}
		if got := walletsIn(settled); len(got) != 1 || got[0].Balance != 14 {
			t.Fatalf("wallet events %+v; want one, 14", got)
		}
	})
}

// A boss's box pays each player the boss's level times the box rate, as a boss's gold.
func TestABossBoxPaysItsGold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		items := &grants{answers: []answer{paidOut(0)}}
		s := sceneWith(t, items, options{roll: middle})
		ayla := owner("Ayla")
		s.g.BoxGold(king, ayla)
		synctest.Wait()
		calls := items.made()
		if len(calls) != 1 || !slices.Equal(goldOf(calls[0]), []int64{180}) || calls[0].Drops[0].GoldCause != "boss" {
			t.Fatalf("calls %+v; want 180 gold, the boss's level 6 times 30, for a boss's box", calls)
		}
	})
}

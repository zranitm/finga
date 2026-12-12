package item

import (
	"math/rand/v2"
	"testing"

	model "finga/internal/model/item"
	"finga/internal/shared/gamedata/gamedatatest"
)

// scripted is a Dice that answers from a list, and panics when asked for more than it was given: a test that draws too often fails.
type scripted struct{ draws []int }

func (s *scripted) IntN(n int) int {
	d := s.draws[0]
	s.draws = s.draws[1:]
	if d < 0 || d >= n {
		panic("a scripted draw outside its range")
	}
	return d
}

// A try draws once, and a second time only for a failure of a try that can break; the rolls decide as the chances say.
func TestATryDrawsOnceAndAgainOnlyForAFailureThatCanBreak(t *testing.T) {
	e := gamedatatest.Shipped(t).Enhance()
	for _, c := range []struct {
		name  string
		from  int
		draws []int
		want  model.EnhanceResult
		left  int
	}{
		{"a sure +1", 0, []int{99}, model.EnhanceSucceeded, 0},
		{"the roll just under the chance", 4, []int{79}, model.EnhanceSucceeded, 0}, // +5 is 80%
		{"the roll at the chance", 4, []int{80}, model.EnhanceFailed, 0},
		{"a failure under +11 draws no break roll", 9, []int{99}, model.EnhanceFailed, 0},
		{"a success at +11 draws no break roll", 10, []int{29}, model.EnhanceSucceeded, 0},
		{"a failure at +11 under 5", 10, []int{30, 4}, model.EnhanceBroke, 0},
		{"a failure at +11 at 5", 10, []int{30, 5}, model.EnhanceFailed, 0},
		{"a failure at +15 under 25", 14, []int{10, 24}, model.EnhanceBroke, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			try, ok := e.TryFor(1, c.from)
			if !ok {
				t.Fatal("no try")
			}
			d := &scripted{draws: c.draws}
			got := rollTry(d, try, c.from)
			if got.Result != c.want || len(d.draws) != c.left || got.From != c.from {
				t.Fatalf("%+v with %d draws left; want %s with %d left", got, len(d.draws), c.want, c.left)
			}
			if (got.BreakRoll != nil) != (len(c.draws) == 2) {
				t.Fatalf("break roll %v for draws %v", got.BreakRoll, c.draws)
			}
			if wantTo := c.from + map[bool]int{true: 1}[got.Result == model.EnhanceSucceeded]; got.To != wantTo {
				t.Fatalf("to %d; want %d", got.To, wantTo)
			}
		})
	}
}

// enhancement.md section 8: across 100,000 seeded tries of each level, the shares that succeed and, of the failures, break land within their chances.
func TestTheChancesHoldAcrossAHundredThousandSeededTriesAtEachLevel(t *testing.T) {
	const tries = 100_000
	const tolerance = 0.008 // five standard deviations at the widest, 50%
	e := gamedatatest.Shipped(t).Enhance()
	dice := rand.New(rand.NewPCG(7, 11))
	for from := range 15 {
		try, ok := e.TryFor(1, from)
		if !ok {
			t.Fatalf("no try from +%d", from)
		}
		var won, failed, broke int
		for range tries {
			switch rollTry(dice, try, from).Result {
			case model.EnhanceSucceeded:
				won++
			case model.EnhanceFailed:
				failed++
			case model.EnhanceBroke:
				broke++
			}
		}
		if got, want := float64(won)/tries, float64(try.Success)/100; got < want-tolerance || got > want+tolerance {
			t.Errorf("+%d: %.4f succeeded; want %.2f", from+1, got, want)
		}
		if lost := failed + broke; lost > 0 {
			if got, want := float64(
				broke,
			)/float64(
				lost,
			), float64(
				try.Break,
			)/100; got < want-tolerance*1.5 ||
				got > want+tolerance*1.5 {
				t.Errorf("+%d: %.4f of the failures broke it; want %.2f", from+1, got, want)
			}
		}
	}
}

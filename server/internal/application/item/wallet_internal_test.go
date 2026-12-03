package item

import (
	"errors"
	"slices"
	"testing"

	model "finga/internal/model/item"
)

// Gold is made only by a drop, a quest, a boss's box or a shop, and destroyed only by a shop, a reset or the fee; trades and the market move it. A credit or a debit for the other direction's cause is refused before it reaches the database, a gold line of a batch included.
func TestGoldTakesOnlyItsDirectionsCauses(t *testing.T) {
	credits := []model.GoldCause{model.GoldDrop, model.GoldQuest, model.GoldBoss, model.GoldShop, model.GoldTrade, model.GoldMarket}
	debits := []model.GoldCause{model.GoldShop, model.GoldReset, model.GoldFee, model.GoldTrade, model.GoldMarket}
	all := []model.GoldCause{model.GoldDrop, model.GoldQuest, model.GoldBoss, model.GoldShop, model.GoldTrade, model.GoldMarket, model.GoldFee, model.GoldReset, "loot", ""}
	for _, c := range all {
		for _, credit := range []bool{true, false} {
			want := slices.Contains(debits, c)
			if credit {
				want = slices.Contains(credits, c)
			}
			err := GoldInput{Amount: 5, Cause: c}.check(credit)
			if want && err != nil || !want && !errors.Is(err, model.ErrBadGoldCause) {
				t.Errorf("cause %q as a credit %v: %v, want accepted %v", c, credit, err, want)
			}
		}
	}
	if goldable(AddInput{Gold: 5, GoldCause: model.GoldFee}) == nil {
		t.Error("a gold line for the fee was taken")
	}
	if err := goldable(AddInput{Gold: 5, GoldCause: model.GoldReset}); !errors.Is(err, model.ErrBadGoldCause) {
		t.Errorf("a gold line for a reset: %v", err)
	}
	if err := goldable(AddInput{Gold: 5}); err != nil {
		t.Errorf("a gold line with no cause, a drop's: %v", err)
	}
	if err := (GoldInput{Amount: 0, Cause: model.GoldDrop}).check(true); !errors.Is(err, model.ErrBadAmount) {
		t.Errorf("an amount of 0: %v", err)
	}
}

package instance_test

import (
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/kernel"
)

// A kill pays its killer gold with no take: the wallet changes under the kill's key, and the player is told the change and the balance.
func TestAKillPaysItsKillerGold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		items := newFakeItems()
		inst, stop := runLootArena(t, data, items, 0.9) // a pouch rarely falls; the gold always does
		defer stop()
		settle(worldtest.TickInterval)
		p := warriorAt(nextToSlime)
		p.Account = kernel.NewAccountID()
		s := join(t, inst, p)
		killSlime(t, inst, p.ID)
		settle(3 * time.Second)
		paid := items.gold(p.ID)
		if paid < 1 {
			t.Fatalf("the killer's wallet holds %d, want the kill's gold", paid)
		}
		told := eventsOf[model.WalletChanged](s)
		if len(told) != 1 || told[0].Balance != paid || told[0].Delta != paid || told[0].Cause != "drop" ||
			told[0].Mob == 0 {
			t.Fatalf("told %+v; want the %d gold gained, for a drop", told, paid)
		}
	})
}

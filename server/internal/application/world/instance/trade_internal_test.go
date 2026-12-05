package instance

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"finga/internal/application/world/holds"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata/gamedatatest"
	"finga/internal/shared/kernel"
)

// tradeBetween is an instance with two players in an open trade, one offering an item.
func tradeBetween(t *testing.T) (i *Instance, a, b *player, run *tradeRun, item kernel.ItemID) {
	t.Helper()
	a, b = &player{}, &player{}
	a.ID, b.ID = kernel.NewCharacterID(), kernel.NewCharacterID()
	i = &Instance{
		data: gamedatatest.Shipped(t), tuning: Tuning{TickInterval: 50 * time.Millisecond}, tick: 10, deps: Services{Holds: holds.New()},
		players: map[kernel.CharacterID]*player{a.ID: a, b.ID: b}, order: []kernel.CharacterID{a.ID, b.ID},
	}
	run = &tradeRun{Trade: model.Invite(uuid.New(), a.ID, b.ID, 99)}
	_ = run.Accept(b.ID)
	item = kernel.NewItemID()
	_ = run.Offer(a.ID, model.TradeOffer{Items: []model.TradeItem{{ID: item, Quantity: 1}}})
	i.deps.Holds.Set(a.ID, run.Held(a.ID))
	a.trade, b.trade = run, run
	i.trades = []*tradeRun{run}
	return i, a, b, run, item
}

func endedFor(p *player) []model.TradeEnded {
	var out []model.TradeEnded
	for _, e := range p.private {
		if end, ok := e.(model.TradeEnded); ok {
			out = append(out, end)
		}
	}
	return out
}

// A player brought into combat by a Damage event on either side ends their trade, as does dying; both hear it, and what was held is free.
func TestCombatAndDeathEndATrade(t *testing.T) {
	fight := func(i *Instance, a, b *player) { // a hit on Ayla by a mob
		i.events = append(i.events, model.Damage{Source: model.EntityRef{Mob: 7}, Target: model.EntityRef{Player: a.ID}})
		i.stampFights()
	}
	swing := func(i *Instance, a, b *player) { // Bruno hitting a mob
		i.events = append(i.events, model.Damage{Source: model.EntityRef{Player: b.ID}, Target: model.EntityRef{Mob: 7}})
		i.stampFights()
	}
	for name, c := range map[string]struct {
		do   func(i *Instance, a, b *player)
		want model.TradeEnd
	}{
		"a hit taken":    {fight, model.TradeCombat},
		"a mob attacked": {swing, model.TradeCombat},
		"a death":        {func(i *Instance, a, b *player) { i.breakTrade(a, model.TradeDied) }, model.TradeDied},
	} {
		i, a, b, run, item := tradeBetween(t)
		c.do(i, a, b)
		for who, p := range map[string]*player{"Ayla": a, "Bruno": b} {
			if end := endedFor(p); len(end) != 1 || end[0].Reason != c.want || end[0].Trade != run.ID {
				t.Errorf("%s, %s: ended %+v; want %s", name, who, end, c.want)
			}
		}
		if a.trade != nil || b.trade != nil || len(i.trades) != 0 || i.deps.Holds.Any(a.ID, item) {
			t.Errorf("%s: the trade or its hold is still there", name)
		}
	}
}

// A trade whose swap already runs isn't ended by combat: the item module finishes it.
func TestCombatDoesntEndASwapAlreadyRunning(t *testing.T) {
	i, a, _, run, _ := tradeBetween(t)
	run.swapping = true
	i.events = append(i.events, model.Damage{Source: model.EntityRef{Mob: 7}, Target: model.EntityRef{Player: a.ID}})
	i.stampFights()
	if len(endedFor(a)) != 0 || a.trade == nil || len(i.trades) != 1 {
		t.Fatal("combat ended a trade whose swap runs")
	}
}

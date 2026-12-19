package item

import (
	"log/slog"
	"math/rand/v2"
	"sync"
)

// cases is the item module's use cases.
type cases struct {
	*ledger
	*stock
	*inventory
	*market
	*shop
	*trade
	*forge
	*wardrobe
	*upkeep
}

// Dice is the module's random source: a whole number from 0 up to n, not including it.
type Dice interface{ IntN(n int) int }

type systemDice struct{}

// IntN draws from the process's random source, which the runtime seeds from the system's.
func (systemDice) IntN(n int) int { return rand.IntN(n) }

// SystemDice is the production random source.
func SystemDice() Dice { return systemDice{} }

// casesDeps are what the use cases is built over.
type casesDeps struct {
	Store   Store
	Content Content
	Logger  *slog.Logger
	Dice    Dice // the forge's random source; a call that rolls needs one
}

// newCases wires the use cases over deps.
func newCases(deps casesDeps) *cases {
	l, st := &ledger{store: deps.Store}, &stock{store: deps.Store}
	wd := &wardrobe{store: deps.Store, content: deps.Content}
	inv := &inventory{ledger: l, stock: st, wardrobe: wd, store: deps.Store, content: deps.Content}
	m := &market{ledger: l, stock: st, store: deps.Store, content: deps.Content, log: deps.Logger}
	m.browse = sync.OnceValue(m.browsable)
	return &cases{
		ledger:    l,
		stock:     st,
		inventory: inv,
		market:    m,
		shop:      &shop{ledger: l, stock: st, store: deps.Store, content: deps.Content},
		trade:     &trade{ledger: l, stock: st, store: deps.Store, content: deps.Content},
		forge: &forge{
			ledger:    l,
			stock:     st,
			wardrobe:  wd,
			inventory: inv,
			store:     deps.Store,
			content:   deps.Content,
			log:       deps.Logger,
			dice:      deps.Dice,
		},
		wardrobe: wd,
		upkeep:   &upkeep{store: deps.Store},
	}
}

package item

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"finga/internal/shared/kernel"
)

// Rules of the wallet.
var (
	ErrBadAmount     = errors.New("item: gold moves by a positive whole amount")
	ErrNotEnoughGold = errors.New("item: the wallet holds less than the debit asks for")
	ErrBadGoldCause  = errors.New("item: unknown gold cause")
)

// GoldCause says what moved gold (economy.md section 6).
type GoldCause string

// The gold causes: the first four make gold, the last four destroy it, and a trade only moves it.
const (
	GoldDrop   GoldCause = "drop"   // a kill's share, the cause ID the drop's
	GoldQuest  GoldCause = "quest"  // a quest's reward
	GoldBoss   GoldCause = "boss"   // a field boss's box
	GoldShop   GoldCause = "shop"   // a shop buying from, or selling to, the player
	GoldTrade  GoldCause = "trade"  // a direct trade's gold from one side to the other
	GoldMarket GoldCause = "market" // a listing's price
	GoldFee    GoldCause = "fee"    // the market's fee
	GoldReset  GoldCause = "reset"  // a paid stat reset
)

// GoldCauses are the causes a caller may name.
var GoldCauses = map[GoldCause]bool{GoldDrop: true, GoldQuest: true, GoldBoss: true, GoldShop: true, GoldTrade: true, GoldMarket: true, GoldFee: true, GoldReset: true}

// Wallet is a character's gold after a change, and the change.
type Wallet struct {
	Balance int64
	Delta   int64 // positive for a credit, negative for a debit
}

// WalletEvent is one line of a wallet's history, kept for good.
type WalletEvent struct {
	Character    kernel.CharacterID
	Delta        int64
	BalanceAfter int64
	Cause        GoldCause
	CauseID      uuid.UUID // the drop, quest, trade or listing; nil for none
	OccurredAt   time.Time
}

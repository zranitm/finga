package item

import (
	"time"

	"github.com/google/uuid"

	"finga/internal/shared/kernel"
)

// EnhanceResult is how a forge try ended.
type EnhanceResult string

// The results.
const (
	EnhanceSucceeded EnhanceResult = "succeeded" // the weapon rose a level
	EnhanceFailed    EnhanceResult = "failed"    // the costs are lost, the weapon keeps its level
	EnhanceBroke     EnhanceResult = "broken"    // a failure from +11 that broke the weapon: it is gone for good
)

// Enhanced is a forge try's outcome: the level the weapon had and has, the chances it was tried at and the rolls that decided it.
type Enhanced struct {
	Result      EnhanceResult
	From, To    int  // the levels before and after; a break leaves To at From
	Chance      int  // percent chance of success
	Roll        int  // 0 to 99: a success when below Chance
	BreakChance int  // percent chance a failure breaks the weapon
	BreakRoll   *int // rolled after a failure that can break: broken when below BreakChance
}

// EnhanceTry is a try as the database keeps it, with what it cost.
type EnhanceTry struct {
	Key       uuid.UUID
	Character kernel.CharacterID
	Item      kernel.ItemID
	Template  string
	Enhanced
	Gold    int64
	Stone   string
	Stones  int
	Essence bool
	TriedAt time.Time
}

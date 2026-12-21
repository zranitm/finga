package item

import (
	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
)

// ErrorRows are the item module's failures as a client reads them: the code, name and message each sentinel answers.
var ErrorRows = []transport.ErrorRow{
	transport.Declare(kernel.ErrItemNotFound, 220001, "ITEM_NOT_FOUND", "item not found"),
	transport.Declare(kernel.ErrSlotTaken, 220002, "SLOT_TAKEN", "that slot is taken"),
	transport.Declare(
		kernel.ErrSlotHoldsOtherItem,
		220003,
		"SLOT_HOLDS_OTHER_ITEM",
		"that slot holds a different item",
	),
	transport.Declare(kernel.ErrStackFull, 220004, "STACK_FULL", "that stack is full"),
	transport.Declare(kernel.ErrEquipTabFull, 220005, "EQUIP_TAB_FULL", "the Equip tab has no free slot"),
	transport.Declare(kernel.ErrUseTabFull, 220006, "USE_TAB_FULL", "the Use tab has no free slot"),
	transport.Declare(kernel.ErrEtcTabFull, 220007, "ETC_TAB_FULL", "the Etc tab has no free slot"),
	transport.Declare(
		kernel.ErrIdempotencyKeyReused,
		220008,
		"IDEMPOTENCY_KEY_REUSED",
		"that request was already made with other arguments",
	),
	transport.Reuse(kernel.ErrBadIdempotencyKey, "bad_idempotency_key", transport.BadID),
	transport.Reuse(kernel.ErrBadCause, "bad_cause", transport.Internal),
	transport.Declare(
		kernel.ErrBadQuantity,
		220009,
		"BAD_QUANTITY",
		"quantity must be at least 1 and no more than the item holds",
	),
	transport.Declare(kernel.ErrBadSlot, 220010, "BAD_SLOT", "slot must be within the tab"),
	transport.Declare(kernel.ErrWrongTab, 220011, "WRONG_TAB", "an item stays in its own tab"),
	transport.Declare(kernel.ErrUnknownItem, 220012, "UNKNOWN_ITEM", "unknown item"),
	transport.Reuse(kernel.ErrBadRoll, "bad_roll", transport.Internal),
	transport.Declare(kernel.ErrItemWorn, 220013, "ITEM_WORN", "unequip it first"),
	transport.Declare(kernel.ErrLevelTooLow, 220014, "LEVEL_TOO_LOW", "your level is too low for that item"),
	transport.Declare(kernel.ErrWrongClass, 220020, "WRONG_CLASS", "your class can't use that item"),
	transport.Declare(
		kernel.ErrSTRTooLow,
		220015,
		"STR_TOO_LOW",
		"the item requires more STR than the character's own",
	),
	transport.Declare(
		kernel.ErrDEXTooLow,
		220016,
		"DEX_TOO_LOW",
		"the item requires more DEX than the character's own",
	),
	transport.Declare(
		kernel.ErrINTTooLow,
		220017,
		"INT_TOO_LOW",
		"the item requires more INT than the character's own",
	),
	transport.Declare(
		kernel.ErrAGITooLow,
		220018,
		"AGI_TOO_LOW",
		"the item requires more AGI than the character's own",
	),
	transport.Declare(
		kernel.ErrVITTooLow,
		220019,
		"VIT_TOO_LOW",
		"the item requires more VIT than the character's own",
	),
	transport.Declare(kernel.ErrWrongEquipSlot, 220021, "WRONG_EQUIP_SLOT", "that item doesn't go there"),
	transport.Declare(kernel.ErrNotEquipment, 220022, "NOT_EQUIPMENT", "only equipment can be worn"),
	transport.Declare(kernel.ErrNothingWorn, 220023, "NOTHING_WORN", "nothing is worn there"),
	transport.Declare(kernel.ErrBadBatchSize, 220026, "BAD_ITEM_BATCH", "name one item to a tab's slots, each once"),
	transport.Declare(kernel.ErrNotEnoughItems, 220024, "NOT_ENOUGH_ITEMS", "you don't have everything it asks for"),
	transport.Declare(kernel.ErrNotUsable, 220025, "NOT_USABLE", "that item can't be used"),
	transport.Declare(kernel.ErrNotAPiece, 220027, "NOT_A_PIECE", "that item holds no wardrobe piece"),
	transport.Declare(kernel.ErrPieceCollected, 220028, "PIECE_COLLECTED", "your wardrobe has that piece"),
	transport.Declare(kernel.ErrUnknownPiece, 220029, "UNKNOWN_PIECE", "that isn't a wardrobe piece"),
	transport.Declare(kernel.ErrWrongLookSlot, 220030, "WRONG_SLOT", "that piece goes in another slot"),
	transport.Declare(
		kernel.ErrPieceNotCollected,
		220031,
		"PIECE_NOT_COLLECTED",
		"your wardrobe hasn't collected that piece",
	),
	transport.Declare(kernel.ErrWrongWeaponKind, 220032, "WRONG_WEAPON_KIND", "your class can't hold that weapon look"),
	transport.Reuse(kernel.ErrBadAmount, "bad_amount", transport.Internal),
	transport.Reuse(kernel.ErrBadGoldCause, "bad_gold_cause", transport.Internal),
	transport.Declare(kernel.ErrNotEnoughGold, 220033, "NOT_ENOUGH_GOLD", "you don't have that much gold"),
	transport.Declare(kernel.ErrListingGone, 220034, "LISTING_GONE", "that listing is gone"),
	transport.Declare(kernel.ErrOwnListing, 220035, "OWN_LISTING", "you can't buy your own listing"),
	transport.Declare(kernel.ErrTooManyListings, 220036, "TOO_MANY_LISTINGS", "you have the most listings already"),
	transport.Declare(kernel.ErrNotAWeapon, 220037, "NOT_A_WEAPON", "only a weapon can be enhanced"),
	transport.Declare(
		kernel.ErrEnhanceStale,
		220038,
		"ENHANCE_STALE",
		"that weapon is not at the level you tried from",
	),
	transport.Declare(kernel.ErrMaxEnhanced, 220039, "MAX_ENHANCED", "that weapon is at the highest level"),
}

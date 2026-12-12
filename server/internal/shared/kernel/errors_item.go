package kernel

// The item module's rules.
var (
	ErrItemNotFound       = Declare(220001, "ITEM_NOT_FOUND", StatusNotFound, "item not found")
	ErrSlotTaken          = Declare(220002, "SLOT_TAKEN", StatusConflict, "that slot is taken")
	ErrSlotHoldsOtherItem = Declare(
		220003,
		"SLOT_HOLDS_OTHER_ITEM",
		StatusConflict,
		"that slot holds a different item",
	)
	ErrStackFull            = Declare(220004, "STACK_FULL", StatusConflict, "that stack is full")
	ErrEquipTabFull         = Declare(220005, "EQUIP_TAB_FULL", StatusConflict, "the Equip tab has no free slot")
	ErrUseTabFull           = Declare(220006, "USE_TAB_FULL", StatusConflict, "the Use tab has no free slot")
	ErrEtcTabFull           = Declare(220007, "ETC_TAB_FULL", StatusConflict, "the Etc tab has no free slot")
	ErrIdempotencyKeyReused = Declare(
		220008,
		"IDEMPOTENCY_KEY_REUSED",
		StatusConflict,
		"that request was already made with other arguments",
	)
	ErrBadIdempotencyKey = NewRule("bad_idempotency_key", BadID)
	ErrBadCause          = NewRule("bad_cause", Internal)
	ErrBadQuantity       = Declare(
		220009,
		"BAD_QUANTITY",
		StatusBadRequest,
		"quantity must be at least 1 and no more than the item holds",
	)
	ErrBadSlot     = Declare(220010, "BAD_SLOT", StatusBadRequest, "slot must be within the tab")
	ErrWrongTab    = Declare(220011, "WRONG_TAB", StatusBadRequest, "an item stays in its own tab")
	ErrUnknownItem = Declare(220012, "UNKNOWN_ITEM", StatusBadRequest, "unknown item")
	ErrBadRoll     = NewRule("bad_roll", Internal)
	ErrItemWorn    = Declare(220013, "ITEM_WORN", StatusConflict, "unequip it first")
	ErrLevelTooLow = Declare(220014, "LEVEL_TOO_LOW", StatusConflict, "your level is too low for that item")
	ErrWrongClass  = Declare(220020, "WRONG_CLASS", StatusConflict, "your class can't use that item")
	ErrSTRTooLow   = Declare(
		220015,
		"STR_TOO_LOW",
		StatusConflict,
		"the item requires more STR than the character's own",
	)
	ErrDEXTooLow = Declare(
		220016,
		"DEX_TOO_LOW",
		StatusConflict,
		"the item requires more DEX than the character's own",
	)
	ErrINTTooLow = Declare(
		220017,
		"INT_TOO_LOW",
		StatusConflict,
		"the item requires more INT than the character's own",
	)
	ErrAGITooLow = Declare(
		220018,
		"AGI_TOO_LOW",
		StatusConflict,
		"the item requires more AGI than the character's own",
	)
	ErrVITTooLow = Declare(
		220019,
		"VIT_TOO_LOW",
		StatusConflict,
		"the item requires more VIT than the character's own",
	)
	ErrWrongEquipSlot = Declare(220021, "WRONG_EQUIP_SLOT", StatusBadRequest, "that item doesn't go there")
	ErrNotEquipment   = Declare(220022, "NOT_EQUIPMENT", StatusBadRequest, "only equipment can be worn")
	ErrNothingWorn    = Declare(220023, "NOTHING_WORN", StatusConflict, "nothing is worn there")
	ErrBadBatchSize   = Declare(
		220026,
		"BAD_ITEM_BATCH",
		StatusBadRequest,
		"name one item to a tab's slots, each once",
	)
	ErrNotEnoughItems = Declare(
		220024,
		"NOT_ENOUGH_ITEMS",
		StatusConflict,
		"you don't have everything it asks for",
	)
	ErrNotUsable         = Declare(220025, "NOT_USABLE", StatusBadRequest, "that item can't be used")
	ErrNotAPiece         = Declare(220027, "NOT_A_PIECE", StatusConflict, "that item holds no wardrobe piece")
	ErrPieceCollected    = Declare(220028, "PIECE_COLLECTED", StatusConflict, "your wardrobe has that piece")
	ErrUnknownPiece      = Declare(220029, "UNKNOWN_PIECE", StatusBadRequest, "that isn't a wardrobe piece")
	ErrWrongLookSlot     = Declare(220030, "WRONG_SLOT", StatusBadRequest, "that piece goes in another slot")
	ErrPieceNotCollected = Declare(
		220031,
		"PIECE_NOT_COLLECTED",
		StatusConflict,
		"your wardrobe hasn't collected that piece",
	)
	ErrWrongWeaponKind = Declare(
		220032,
		"WRONG_WEAPON_KIND",
		StatusConflict,
		"your class can't hold that weapon look",
	)
	ErrBadAmount       = NewRule("bad_amount", Internal)
	ErrBadGoldCause    = NewRule("bad_gold_cause", Internal)
	ErrNotEnoughGold   = Declare(220033, "NOT_ENOUGH_GOLD", StatusConflict, "you don't have that much gold")
	ErrListingGone     = Declare(220034, "LISTING_GONE", StatusConflict, "that listing is gone")
	ErrOwnListing      = Declare(220035, "OWN_LISTING", StatusConflict, "you can't buy your own listing")
	ErrTooManyListings = Declare(220036, "TOO_MANY_LISTINGS", StatusConflict, "you have the most listings already")
	ErrNotAWeapon      = Declare(220037, "NOT_A_WEAPON", StatusBadRequest, "only a weapon can be enhanced")
	ErrEnhanceStale    = Declare(
		220038,
		"ENHANCE_STALE",
		StatusConflict,
		"that weapon is not at the level you tried from",
	)
	ErrMaxEnhanced = Declare(220039, "MAX_ENHANCED", StatusConflict, "that weapon is at the highest level")
)

package failure

// Every failure a client can meet, by a six-digit code (area, then case) never reused; Message is for developers.

// 10: requests, and what any module may answer.
var (
	MalformedBody    = Public{100001, "MALFORMED_BODY", "malformed request body"}
	MissingField     = Public{100002, "MISSING_FIELD", "missing a required field"}
	BodyTooLarge     = Public{100003, "BODY_TOO_LARGE", "request body too large"}
	BodyTimeout      = Public{100004, "BODY_TIMEOUT", "request body not received in time"}
	NoSuchEndpoint   = Public{100005, "NO_SUCH_ENDPOINT", "no such endpoint"}
	MethodNotAllowed = Public{100006, "METHOD_NOT_ALLOWED", "method not allowed"}
	RateLimited      = Public{100007, "RATE_LIMITED", "slow down"}
	NotImplemented   = Public{100008, "NOT_IMPLEMENTED", "not available yet"}
	BadID            = Public{100009, "BAD_ID", "malformed ID"}
	Internal         = Public{100010, "INTERNAL", "something went wrong"}
	Unavailable      = Public{100011, "UNAVAILABLE", "the server is busy; try again"}
)

// 11: accounts and sessions.
var (
	Unauthenticated  = Public{110001, "UNAUTHENTICATED", "invalid credentials or session"}
	AccountNotFound  = Public{110002, "ACCOUNT_NOT_FOUND", "account not found"}
	UsernameTaken    = Public{110003, "USERNAME_TAKEN", "that username is taken"}
	LoginRateLimited = Public{110004, "LOGIN_RATE_LIMITED", "too many login attempts, try again in a minute"}
	BadUsername      = Public{110005, "BAD_USERNAME", "username must be 3 to 16 letters, digits or underscores"}
	BadPassword      = Public{110006, "BAD_PASSWORD", "password must be 8 to 128 characters"}
	SessionRace      = Public{110007, "SESSION_RACE", "another login is in progress, try again"}
	BadKeyBindings   = Public{110008, "BAD_KEY_BINDINGS", "key bindings: at most 64, each action and key 1 to 32 letters or digits, no key twice, and no Enter, Esc, system or browser key"}
	BadZoom          = Public{110009, "BAD_ZOOM", "zoom must be from 0 to 1"}
)

// 12: characters.
var (
	CharacterNotFound  = Public{120001, "CHARACTER_NOT_FOUND", "character not found"}
	NameTaken          = Public{120002, "NAME_TAKEN", "that name is taken"}
	BadCharacterName   = Public{120003, "BAD_CHARACTER_NAME", "name must be 3 to 12 letters and digits, starting with a letter"}
	ClassUnavailable   = Public{120004, "CLASS_UNAVAILABLE", "that class is not available"}
	CharacterSlotsFull = Public{120005, "CHARACTER_SLOTS_FULL", "this account already has the most characters allowed"}
	UnknownClass       = Public{120006, "UNKNOWN_CLASS", "unknown class"}
	BadSkillBar        = Public{120007, "BAD_SKILL_BAR", "a skill bar has eight keys, each empty or an active skill"}
)

// 22: items.
var (
	ItemNotFound         = Public{220001, "ITEM_NOT_FOUND", "item not found"}
	SlotTaken            = Public{220002, "SLOT_TAKEN", "that slot is taken"}
	SlotHoldsOtherItem   = Public{220003, "SLOT_HOLDS_OTHER_ITEM", "that slot holds a different item"}
	StackFull            = Public{220004, "STACK_FULL", "that stack is full"}
	EquipTabFull         = Public{220005, "EQUIP_TAB_FULL", "the Equip tab has no free slot"}
	UseTabFull           = Public{220006, "USE_TAB_FULL", "the Use tab has no free slot"}
	EtcTabFull           = Public{220007, "ETC_TAB_FULL", "the Etc tab has no free slot"}
	IdempotencyKeyReused = Public{220008, "IDEMPOTENCY_KEY_REUSED", "that request was already made with other arguments"}
	BadQuantity          = Public{220009, "BAD_QUANTITY", "quantity must be at least 1 and no more than the item holds"}
	BadSlot              = Public{220010, "BAD_SLOT", "slot must be within the tab"}
	WrongTab             = Public{220011, "WRONG_TAB", "an item stays in its own tab"}
	UnknownItem          = Public{220012, "UNKNOWN_ITEM", "unknown item"}
	ItemWorn             = Public{220013, "ITEM_WORN", "unequip it first"}
	LevelTooLow          = Public{220014, "LEVEL_TOO_LOW", "your level is too low for that item"}
	STRTooLow            = Public{220015, "STR_TOO_LOW", "the item requires more STR than the character's own"}
	DEXTooLow            = Public{220016, "DEX_TOO_LOW", "the item requires more DEX than the character's own"}
	INTTooLow            = Public{220017, "INT_TOO_LOW", "the item requires more INT than the character's own"}
	AGITooLow            = Public{220018, "AGI_TOO_LOW", "the item requires more AGI than the character's own"}
	VITTooLow            = Public{220019, "VIT_TOO_LOW", "the item requires more VIT than the character's own"}
	WrongClass           = Public{220020, "WRONG_CLASS", "your class can't use that item"}
	WrongEquipSlot       = Public{220021, "WRONG_EQUIP_SLOT", "that item doesn't go there"}
	NotEquipment         = Public{220022, "NOT_EQUIPMENT", "only equipment can be worn"}
	NothingWorn          = Public{220023, "NOTHING_WORN", "nothing is worn there"}
	NotEnoughItems       = Public{220024, "NOT_ENOUGH_ITEMS", "you don't have everything it asks for"}
	NotUsable            = Public{220025, "NOT_USABLE", "that item can't be used"}
	BadItemBatch         = Public{220026, "BAD_ITEM_BATCH", "name one item to a tab's slots, each once"}
	NotAPiece            = Public{220027, "NOT_A_PIECE", "that item holds no wardrobe piece"}
	PieceCollected       = Public{220028, "PIECE_COLLECTED", "your wardrobe has that piece"}
	UnknownPiece         = Public{220029, "UNKNOWN_PIECE", "that isn't a wardrobe piece"}
	WrongSlot            = Public{220030, "WRONG_SLOT", "that piece goes in another slot"}
	PieceNotCollected    = Public{220031, "PIECE_NOT_COLLECTED", "your wardrobe hasn't collected that piece"}
	WrongWeaponKind      = Public{220032, "WRONG_WEAPON_KIND", "your class can't hold that weapon look"}
	NotEnoughGold        = Public{220033, "NOT_ENOUGH_GOLD", "you don't have that much gold"}
	ListingGone          = Public{220034, "LISTING_GONE", "that listing is gone"}
	OwnListing           = Public{220035, "OWN_LISTING", "you can't buy your own listing"}
	TooManyListings      = Public{220036, "TOO_MANY_LISTINGS", "you have the most listings already"}
	NotAWeapon           = Public{220037, "NOT_A_WEAPON", "only a weapon can be enhanced"}
	EnhanceStale         = Public{220038, "ENHANCE_STALE", "that weapon is not at the level you tried from"}
	MaxEnhanced          = Public{220039, "MAX_ENHANCED", "that weapon is at the highest level"}
)

// 33: the world and quests.
var (
	CharacterDead        = Public{330001, "CHARACTER_DEAD", "you can't do that while dead"}
	NotEnoughPoints      = Public{330002, "NOT_ENOUGH_POINTS", "you don't have that many points"}
	PointsChanged        = Public{330003, "POINTS_CHANGED", "your points changed; try again"}
	NoFreeReset          = Public{330004, "NO_FREE_RESET", "your free reset is used"}
	BadPoints            = Public{330005, "BAD_POINTS", "spend at least one point, and none below zero"}
	NpcOutOfReach        = Public{330006, "NPC_OUT_OF_REACH", "move closer"}
	QuestUnavailable     = Public{330007, "QUEST_UNAVAILABLE", "that quest isn't offered here"}
	QuestConditionsUnmet = Public{330008, "QUEST_CONDITIONS_UNMET", "you don't meet that quest's conditions yet"}
	QuestAlreadyActive   = Public{330009, "QUEST_ALREADY_ACTIVE", "you have that quest already"}
	QuestAlreadyFinished = Public{330010, "QUEST_ALREADY_FINISHED", "you've finished that quest"}
	TooManyQuests        = Public{330011, "TOO_MANY_QUESTS", "you have the most active quests already"}
	QuestNotReady        = Public{330012, "QUEST_NOT_READY", "that quest isn't finished yet"}
	HPFull               = Public{330013, "HP_FULL", "your HP is already full"}
	NotEnoughSkillPoints = Public{330014, "NOT_ENOUGH_SKILL_POINTS", "you don't have that many skill points"}
	SkillPointsChanged   = Public{330015, "SKILL_POINTS_CHANGED", "your skill points changed; try again"}
	SkillNotLearnable    = Public{330016, "SKILL_NOT_LEARNABLE", "your class can't learn that skill"}
	BadSkillPoints       = Public{330017, "BAD_SKILL_POINTS", "invest at least one skill point, and none below zero"}
	SkillNotLearned      = Public{330018, "SKILL_NOT_LEARNED", "put a point in that skill first"}
	SkillPassive         = Public{330019, "SKILL_PASSIVE", "a passive skill is always on"}
	NotInTown            = Public{330020, "NOT_IN_TOWN", "you can't use that in town"}
	SkillCoolingDown     = Public{330021, "SKILL_COOLING_DOWN", "that skill isn't ready yet"}
	NotEnoughEnergy      = Public{330022, "NOT_ENOUGH_ENERGY", "not enough energy"}
	SkillWaiting         = Public{330023, "SKILL_WAITING", "another skill is already waiting for its turn"}
	PromotionUnmet       = Public{330024, "PROMOTION_CONDITIONS_UNMET", "you don't meet every condition yet"}
	NotYourNextClass     = Public{330025, "NOT_YOUR_NEXT_CLASS", "this trainer can't promote you to that class"}
	// Retired, no longer answered, and kept so the codes are never reused: a teleport names a waypoint alone, so no map is named to refuse.
	TeleportUnknownMap      = Public{330026, "TELEPORT_UNKNOWN_MAP", "there's no such map"}
	TeleportSameMap         = Public{330027, "TELEPORT_SAME_MAP", "you're already on that map"}
	TeleportDead            = Public{330028, "TELEPORT_DEAD", "you can't teleport while dead"}
	TeleportBusy            = Public{330029, "TELEPORT_BUSY", "you're already teleporting"}
	SkillLocked             = Public{330030, "SKILL_LOCKED", "your level is too low for that skill"}
	BadSkillWay             = Public{330031, "BAD_SKILL_WAY", "a moving skill's way must be a unit vector and a length of 0 or more"}
	CantAct                 = Public{330032, "CANT_ACT", "you can't act right now"}
	Silenced                = Public{330033, "SILENCED", "you can't use skills while silenced"}
	SkillChainNotReady      = Public{330034, "SKILL_CHAIN_NOT_READY", "that follow-up isn't offered now: its key's root doesn't chain to it, or its condition didn't hold"}
	NotControlled           = Public{330035, "NOT_CONTROLLED", "a break-free skill goes only while you're held: stunned, frozen, asleep, knocked down or pinned"}
	TraitUnknown            = Public{330036, "TRAIT_UNKNOWN", "that skill has no such trait"}
	InCombat                = Public{330037, "IN_COMBAT", "you can't change traits or looks in combat"}
	TraitLocked             = Public{330038, "TRAIT_LOCKED", "that trait opens once the skill reaches its last evolution"}
	PouchGone               = Public{330039, "POUCH_GONE", "that pouch is gone, or the item is already taken"}
	PouchOutOfReach         = Public{330040, "POUCH_OUT_OF_REACH", "that pouch is too far away"}
	TakeBusy                = Public{330041, "TAKE_BUSY", "you're still taking that, or your last pick"}
	NotARegion              = Public{330042, "NOT_A_REGION", "only a region has channels"}
	SameChannel             = Public{330043, "SAME_CHANNEL", "you're already in that channel"}
	NoSuchChannel           = Public{330044, "NO_SUCH_CHANNEL", "that channel isn't open"}
	ChannelFull             = Public{330045, "CHANNEL_FULL", "that channel is full"}
	TeleportUnknownWaypoint = Public{330046, "TELEPORT_UNKNOWN_WAYPOINT", "there's no such waypoint"}
	TeleportNotFound        = Public{330047, "TELEPORT_NOT_FOUND", "you haven't found that waypoint yet"}
	NotAtAGate              = Public{330048, "NOT_AT_A_GATE", "you're not at a gate"}
	TradeNobody             = Public{330049, "TRADE_NOBODY", "that player isn't here, near enough or free to trade"}
	TradeBusy               = Public{330050, "TRADE_BUSY", "one of you is in a trade already, or has an invite waiting"}
	NoTrade                 = Public{330051, "NO_TRADE", "that trade isn't open, or it ended"}
	TradeOrder              = Public{330052, "TRADE_ORDER", "lock your side before confirming, and both sides lock before either confirms"}
	TradeBadOffer           = Public{330053, "TRADE_BAD_OFFER", "an offer holds an item twice, a count below one, too many items, or gold below nothing"}
	TradeApart              = Public{330054, "TRADE_APART", "you are too far apart to trade"}
	ItemHeld                = Public{330055, "ITEM_HELD", "that item is offered in an open trade"}
	TradeCombat             = Public{330056, "TRADE_IN_COMBAT", "you can't trade in combat"}
)

// 44: parties and chat.
var (
	NotPartyLeader  = Public{440001, "NOT_PARTY_LEADER", "only the party leader can do that"}
	PartyFull       = Public{440002, "PARTY_FULL", "the party is full"}
	AlreadyInParty  = Public{440003, "ALREADY_IN_PARTY", "the player accepting an invite is in a party already"}
	TargetInParty   = Public{440004, "TARGET_IN_PARTY", "the character invited is in a party already"}
	NoParty         = Public{440005, "NO_PARTY", "not in a party"}
	NotPartyMember  = Public{440006, "NOT_PARTY_MEMBER", "not a member of your party"}
	TargetNotOnMap  = Public{440007, "TARGET_NOT_ON_MAP", "that character is not on your map"}
	AlreadyInvited  = Public{440008, "ALREADY_INVITED", "already invited"}
	InviteExpired   = Public{440009, "INVITE_EXPIRED", "the invite has expired"}
	InviteSelf      = Public{440010, "INVITE_SELF", "you cannot invite yourself"}
	ChatEmpty       = Public{440011, "CHAT_EMPTY", "nothing to say"}
	ChatTooLong     = Public{440012, "CHAT_TOO_LONG", "that chat line is too long"}
	BadChatChannel  = Public{440013, "BAD_CHAT_CHANNEL", "unknown chat channel"}
	ChatNoParty     = Public{440014, "CHAT_NO_PARTY", "you have no party"}
	ChatRateLimited = Public{440015, "CHAT_RATE_LIMITED", "too many chat lines; slow down"}
	// 440016, PARTY_CHAT_UNAVAILABLE, is retired: no module ever answered it.
)

// 55: PvP matches, their queue and ratings.
var (
	PvpNotPromoted   = Public{550001, "PVP_NOT_PROMOTED", "only a promoted character can fight in PvP"}
	PvpAlreadyQueued = Public{550002, "PVP_ALREADY_QUEUED", "already in a PvP queue"}
	PvpNotQueued     = Public{550003, "PVP_NOT_QUEUED", "not in a PvP queue"}
	PvpPartyTooBig   = Public{550004, "PVP_PARTY_TOO_BIG", "the party is larger than the mode allows"}
	PvpPartyNotReady = Public{550005, "PVP_PARTY_NOT_READY", "a party member is offline, not promoted, in a match or queued"}
	PvpInMatch       = Public{550006, "PVP_IN_MATCH", "not while in a match"}
	PvpOfferGone     = Public{550007, "PVP_OFFER_GONE", "that offer lapsed or was declined"}
	PvpNotInMatch    = Public{550008, "PVP_NOT_IN_MATCH", "not in a match"}
	MatchNotStarted  = Public{550009, "MATCH_NOT_STARTED", "the round hasn't started"}
	BadPvpBuild      = Public{550010, "BAD_PVP_BUILD", "an arena build has eight keys, each empty or one of the class's active skills, with each trait one of its skill's"}
	PvpUnknownMode   = Public{550011, "PVP_UNKNOWN_MODE", "unknown PvP mode"}
	PvpPartyChanged  = Public{550012, "PVP_PARTY_CHANGED", "the party changed while it queued"}
	NotOnArenaBar    = Public{550013, "NOT_ON_ARENA_BAR", "in a match, only the skills on the arena bar can be used"}
)

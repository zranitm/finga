package kernel

// The world module's rules; a class the data no longer has is ErrClassUnavailable, and a template that is no potion ErrNotUsable.
var (
	ErrMapBusy      = NewRule("map_busy", Unavailable).Retryable() // its inbox is full this tick
	ErrNoMap        = NewRule("no_map", Internal)
	ErrWorldStopped = NewRule(
		"world_stopped",
		Unavailable,
	).Retryable()
	// the map is restarting or shutting down
	ErrNotSubscribed = NewRule("not_subscribed", Internal)
	ErrCharacterDead = Declare(330001, "CHARACTER_DEAD", StatusConflict, "you can't do that while dead")
	ErrNpcOutOfReach = Declare(330006, "NPC_OUT_OF_REACH", StatusConflict, "move closer")
	ErrNotAtAGate    = Declare(330048, "NOT_AT_A_GATE", StatusConflict, "you're not at a gate")
	ErrTradeNobody   = Declare(
		330049,
		"TRADE_NOBODY",
		StatusConflict,
		"that player isn't here, near enough or free to trade",
	)
	ErrTradeBusy = Declare(
		330050,
		"TRADE_BUSY",
		StatusConflict,
		"one of you is in a trade already, or has an invite waiting",
	)
	ErrNoTrade    = Declare(330051, "NO_TRADE", StatusConflict, "that trade isn't open, or it ended")
	ErrTradeOrder = Declare(
		330052,
		"TRADE_ORDER",
		StatusConflict,
		"lock your side before confirming, and both sides lock before either confirms",
	)
	ErrTradeBadOffer = Declare(
		330053,
		"TRADE_BAD_OFFER",
		StatusUnprocessableEntity,
		"an offer holds an item twice, a count below one, too many items, or gold below nothing",
	)
	ErrTradeApart           = Declare(330054, "TRADE_APART", StatusConflict, "you are too far apart to trade")
	ErrTradeCombat          = Declare(330056, "TRADE_IN_COMBAT", StatusConflict, "you can't trade in combat")
	ErrItemHeld             = Declare(330055, "ITEM_HELD", StatusConflict, "that item is offered in an open trade")
	ErrQuestUnavailable     = Declare(330007, "QUEST_UNAVAILABLE", StatusConflict, "that quest isn't offered here")
	ErrQuestConditionsUnmet = Declare(
		330008,
		"QUEST_CONDITIONS_UNMET",
		StatusConflict,
		"you don't meet that quest's conditions yet",
	)
	ErrQuestAlreadyActive   = Declare(330009, "QUEST_ALREADY_ACTIVE", StatusConflict, "you have that quest already")
	ErrQuestAlreadyFinished = Declare(
		330010,
		"QUEST_ALREADY_FINISHED",
		StatusConflict,
		"you've finished that quest",
	)
	ErrTooManyQuests = Declare(
		330011,
		"TOO_MANY_QUESTS",
		StatusConflict,
		"you have the most active quests already",
	)
	ErrQuestNotReady   = Declare(330012, "QUEST_NOT_READY", StatusConflict, "that quest isn't finished yet")
	ErrHPFull          = Declare(330013, "HP_FULL", StatusConflict, "your HP is already full")
	ErrPointsChanged   = Declare(330003, "POINTS_CHANGED", StatusConflict, "your points changed; try again")
	ErrNotEnoughPoints = Declare(
		330002,
		"NOT_ENOUGH_POINTS",
		StatusConflict,
		"you don't have that many points",
	)
	ErrNoFreeReset = Declare(330004, "NO_FREE_RESET", StatusConflict, "your free reset is used")
	ErrBadPoints   = Declare(
		330005,
		"BAD_POINTS",
		StatusBadRequest,
		"spend at least one point, and none below zero",
	)
	ErrSkillPointsChanged = Declare(
		330015,
		"SKILL_POINTS_CHANGED",
		StatusConflict,
		"your skill points changed; try again",
	)
	ErrNotEnoughSkillPoints = Declare(
		330014,
		"NOT_ENOUGH_SKILL_POINTS",
		StatusConflict,
		"you don't have that many skill points",
	)
	ErrSkillNotLearnable = Declare(
		330016,
		"SKILL_NOT_LEARNABLE",
		StatusConflict,
		"your class can't learn that skill",
	)
	ErrBadSkillPoints = Declare(
		330017,
		"BAD_SKILL_POINTS",
		StatusBadRequest,
		"invest at least one skill point, and none below zero",
	)
	ErrSkillNotLearned = Declare(
		330018,
		"SKILL_NOT_LEARNED",
		StatusConflict,
		"put a point in that skill first",
	)
	ErrSkillPassive     = Declare(330019, "SKILL_PASSIVE", StatusBadRequest, "a passive skill is always on")
	ErrNotInTown        = Declare(330020, "NOT_IN_TOWN", StatusConflict, "you can't use that in town")
	ErrSkillCoolingDown = Declare(330021, "SKILL_COOLING_DOWN", StatusConflict, "that skill isn't ready yet")
	ErrNotEnoughEnergy  = Declare(330022, "NOT_ENOUGH_ENERGY", StatusConflict, "not enough energy")
	ErrSkillWaiting     = Declare(
		330023,
		"SKILL_WAITING",
		StatusConflict,
		"another skill is already waiting for its turn",
	)
	ErrPromotionConditionsUnmet = Declare(
		330024,
		"PROMOTION_CONDITIONS_UNMET",
		StatusConflict,
		"you don't meet every condition yet",
	)
	ErrNotYourNextClass = Declare(
		330025,
		"NOT_YOUR_NEXT_CLASS",
		StatusConflict,
		"this trainer can't promote you to that class",
	)
	ErrTeleportDead            = Declare(330028, "TELEPORT_DEAD", StatusConflict, "you can't teleport while dead")
	ErrTeleportBusy            = Declare(330029, "TELEPORT_BUSY", StatusConflict, "you're already teleporting")
	ErrTeleportUnknownWaypoint = Declare(
		330046,
		"TELEPORT_UNKNOWN_WAYPOINT",
		StatusNotFound,
		"there's no such waypoint",
	)
	ErrTeleportNotFound = Declare(
		330047,
		"TELEPORT_NOT_FOUND",
		StatusConflict,
		"you haven't found that waypoint yet",
	)
	ErrNotARegion    = Declare(330042, "NOT_A_REGION", StatusConflict, "only a region has channels")
	ErrSameChannel   = Declare(330043, "SAME_CHANNEL", StatusConflict, "you're already in that channel")
	ErrNoSuchChannel = Declare(330044, "NO_SUCH_CHANNEL", StatusNotFound, "that channel isn't open")
	ErrChannelFull   = Declare(330045, "CHANNEL_FULL", StatusConflict, "that channel is full")
	ErrSkillLocked   = Declare(
		330030,
		"SKILL_LOCKED",
		StatusConflict,
		"your level is too low for that skill",
	)
	ErrBadSkillWay = Declare(
		330031,
		"BAD_SKILL_WAY",
		StatusBadRequest,
		"a moving skill's way must be a unit vector and a length of 0 or more",
	)
	ErrCantAct            = Declare(330032, "CANT_ACT", StatusConflict, "you can't act right now")
	ErrSilenced           = Declare(330033, "SILENCED", StatusConflict, "you can't use skills while silenced")
	ErrSkillChainNotReady = Declare(
		330034,
		"SKILL_CHAIN_NOT_READY",
		StatusConflict,
		"that follow-up isn't offered now: its key's root doesn't chain to it, or its condition didn't hold",
	)
	ErrNotControlled = Declare(
		330035,
		"NOT_CONTROLLED",
		StatusConflict,
		"a break-free skill goes only while you're held: stunned, frozen, asleep, knocked down or pinned",
	)
	ErrTraitUnknown = Declare(330036, "TRAIT_UNKNOWN", StatusBadRequest, "that skill has no such trait")
	ErrTraitLocked  = Declare(
		330038,
		"TRAIT_LOCKED",
		StatusConflict,
		"that trait opens once the skill reaches its last evolution",
	)
	ErrInCombat = Declare(
		330037,
		"IN_COMBAT",
		StatusConflict,
		"you can't change traits or looks in combat",
	)
	ErrPouchGone = Declare(
		330039,
		"POUCH_GONE",
		StatusConflict,
		"that pouch is gone, or the item is already taken",
	)
	ErrPouchOutOfReach = Declare(330040, "POUCH_OUT_OF_REACH", StatusConflict, "that pouch is too far away")
	ErrTakeBusy        = Declare(
		330041,
		"TAKE_BUSY",
		StatusConflict,
		"you're still taking that, or your last pick",
	)
)

// Retired, no longer answered, and kept so the codes are never reused: a teleport names a waypoint alone, so no map is named to refuse.
var (
	_ = NewPublic(330026, "TELEPORT_UNKNOWN_MAP", StatusNotFound, "there's no such map")
	_ = NewPublic(330027, "TELEPORT_SAME_MAP", StatusConflict, "you're already on that map")
)

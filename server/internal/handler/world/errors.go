package world

import (
	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
)

// ErrorRows are the world module's failures as a client reads them: the code, name and message each sentinel answers.
var ErrorRows = []transport.ErrorRow{
	transport.Reuse(kernel.ErrBadAim, "bad_aim", transport.MalformedBody),
	transport.Reuse(kernel.ErrTooManyPicks, "too_many_picks", transport.MalformedBody),
	transport.Reuse(kernel.ErrMapBusy, "map_busy", transport.Unavailable),
	transport.Reuse(kernel.ErrNoMap, "no_map", transport.Internal),
	transport.Reuse(kernel.ErrWorldStopped, "world_stopped", transport.Unavailable),
	transport.Declare(kernel.ErrCharacterDead, 330001, "CHARACTER_DEAD", "you can't do that while dead"),
	transport.Declare(kernel.ErrNpcOutOfReach, 330006, "NPC_OUT_OF_REACH", "move closer"),
	transport.Declare(kernel.ErrNotAtAGate, 330048, "NOT_AT_A_GATE", "you're not at a gate"),
	transport.Declare(
		kernel.ErrTradeNobody,
		330049,
		"TRADE_NOBODY",
		"that player isn't here, near enough or free to trade",
	),
	transport.Declare(
		kernel.ErrTradeBusy,
		330050,
		"TRADE_BUSY",
		"one of you is in a trade already, or has an invite waiting",
	),
	transport.Declare(kernel.ErrNoTrade, 330051, "NO_TRADE", "that trade isn't open, or it ended"),
	transport.Declare(
		kernel.ErrTradeOrder,
		330052,
		"TRADE_ORDER",
		"lock your side before confirming, and both sides lock before either confirms",
	),
	transport.Declare(
		kernel.ErrTradeBadOffer,
		330053,
		"TRADE_BAD_OFFER",
		"an offer holds an item twice, a count below one, too many items, or gold below nothing",
	),
	transport.Declare(kernel.ErrTradeApart, 330054, "TRADE_APART", "you are too far apart to trade"),
	transport.Declare(kernel.ErrTradeCombat, 330056, "TRADE_IN_COMBAT", "you can't trade in combat"),
	transport.Declare(kernel.ErrItemHeld, 330055, "ITEM_HELD", "that item is offered in an open trade"),
	transport.Declare(kernel.ErrQuestUnavailable, 330007, "QUEST_UNAVAILABLE", "that quest isn't offered here"),
	transport.Declare(
		kernel.ErrQuestConditionsUnmet,
		330008,
		"QUEST_CONDITIONS_UNMET",
		"you don't meet that quest's conditions yet",
	),
	transport.Declare(kernel.ErrQuestAlreadyActive, 330009, "QUEST_ALREADY_ACTIVE", "you have that quest already"),
	transport.Declare(kernel.ErrQuestAlreadyFinished, 330010, "QUEST_ALREADY_FINISHED", "you've finished that quest"),
	transport.Declare(kernel.ErrTooManyQuests, 330011, "TOO_MANY_QUESTS", "you have the most active quests already"),
	transport.Declare(kernel.ErrQuestNotReady, 330012, "QUEST_NOT_READY", "that quest isn't finished yet"),
	transport.Declare(kernel.ErrHPFull, 330013, "HP_FULL", "your HP is already full"),
	transport.Declare(kernel.ErrPointsChanged, 330003, "POINTS_CHANGED", "your points changed; try again"),
	transport.Declare(kernel.ErrNotEnoughPoints, 330002, "NOT_ENOUGH_POINTS", "you don't have that many points"),
	transport.Declare(kernel.ErrNoFreeReset, 330004, "NO_FREE_RESET", "your free reset is used"),
	transport.Declare(kernel.ErrBadPoints, 330005, "BAD_POINTS", "spend at least one point, and none below zero"),
	transport.Declare(
		kernel.ErrSkillPointsChanged,
		330015,
		"SKILL_POINTS_CHANGED",
		"your skill points changed; try again",
	),
	transport.Declare(
		kernel.ErrNotEnoughSkillPoints,
		330014,
		"NOT_ENOUGH_SKILL_POINTS",
		"you don't have that many skill points",
	),
	transport.Declare(kernel.ErrSkillNotLearnable, 330016, "SKILL_NOT_LEARNABLE", "your class can't learn that skill"),
	transport.Declare(
		kernel.ErrBadSkillPoints,
		330017,
		"BAD_SKILL_POINTS",
		"invest at least one skill point, and none below zero",
	),
	transport.Declare(kernel.ErrSkillNotLearned, 330018, "SKILL_NOT_LEARNED", "put a point in that skill first"),
	transport.Declare(kernel.ErrSkillPassive, 330019, "SKILL_PASSIVE", "a passive skill is always on"),
	transport.Declare(kernel.ErrSkillCoolingDown, 330021, "SKILL_COOLING_DOWN", "that skill isn't ready yet"),
	transport.Declare(kernel.ErrNotEnoughEnergy, 330022, "NOT_ENOUGH_ENERGY", "not enough energy"),
	transport.Declare(kernel.ErrSkillWaiting, 330023, "SKILL_WAITING", "another skill is already waiting for its turn"),
	transport.Declare(
		kernel.ErrPromotionConditionsUnmet,
		330024,
		"PROMOTION_CONDITIONS_UNMET",
		"you don't meet every condition yet",
	),
	transport.Declare(
		kernel.ErrNotYourNextClass,
		330025,
		"NOT_YOUR_NEXT_CLASS",
		"this trainer can't promote you to that class",
	),
	transport.Declare(kernel.ErrTeleportDead, 330028, "TELEPORT_DEAD", "you can't teleport while dead"),
	transport.Declare(kernel.ErrTeleportBusy, 330029, "TELEPORT_BUSY", "you're already teleporting"),
	transport.Declare(
		kernel.ErrTeleportUnknownWaypoint,
		330046,
		"TELEPORT_UNKNOWN_WAYPOINT",
		"there's no such waypoint",
	),
	transport.Declare(kernel.ErrTeleportNotFound, 330047, "TELEPORT_NOT_FOUND", "you haven't found that waypoint yet"),
	transport.Declare(kernel.ErrNotARegion, 330042, "NOT_A_REGION", "only a region has channels"),
	transport.Declare(kernel.ErrSameChannel, 330043, "SAME_CHANNEL", "you're already in that channel"),
	transport.Declare(kernel.ErrNoSuchChannel, 330044, "NO_SUCH_CHANNEL", "that channel isn't open"),
	transport.Declare(kernel.ErrChannelFull, 330045, "CHANNEL_FULL", "that channel is full"),
	transport.Declare(kernel.ErrSkillLocked, 330030, "SKILL_LOCKED", "your level is too low for that skill"),
	transport.Declare(
		kernel.ErrBadSkillWay,
		330031,
		"BAD_SKILL_WAY",
		"a moving skill's way must be a unit vector and a length of 0 or more",
	),
	transport.Declare(kernel.ErrCantAct, 330032, "CANT_ACT", "you can't act right now"),
	transport.Declare(kernel.ErrSilenced, 330033, "SILENCED", "you can't use skills while silenced"),
	transport.Declare(
		kernel.ErrSkillChainNotReady,
		330034,
		"SKILL_CHAIN_NOT_READY",
		"that follow-up isn't offered now: its key's root doesn't chain to it, or its condition didn't hold",
	),
	transport.Declare(
		kernel.ErrNotControlled,
		330035,
		"NOT_CONTROLLED",
		"a break-free skill goes only while you're held: stunned, frozen, asleep, knocked down or pinned",
	),
	transport.Declare(kernel.ErrTraitUnknown, 330036, "TRAIT_UNKNOWN", "that skill has no such trait"),
	transport.Declare(
		kernel.ErrTraitLocked,
		330038,
		"TRAIT_LOCKED",
		"that trait opens once the skill reaches its last evolution",
	),
	transport.Declare(kernel.ErrInCombat, 330037, "IN_COMBAT", "you can't change traits or looks in combat"),
	transport.Declare(kernel.ErrPouchGone, 330039, "POUCH_GONE", "that pouch is gone, or the item is already taken"),
	transport.Declare(kernel.ErrPouchOutOfReach, 330040, "POUCH_OUT_OF_REACH", "that pouch is too far away"),
	transport.Declare(kernel.ErrTakeBusy, 330041, "TAKE_BUSY", "you're still taking that, or your last pick"),
}

// Retired, no longer answered, and kept so the codes are never reused: a teleport names a waypoint alone, so no map is named to refuse, and no skill is refused in town.
var (
	_ = transport.NewPublic(330020, "NOT_IN_TOWN", "you can't use that in town")
	_ = transport.NewPublic(330026, "TELEPORT_UNKNOWN_MAP", "there's no such map")
	_ = transport.NewPublic(330027, "TELEPORT_SAME_MAP", "you're already on that map")
)

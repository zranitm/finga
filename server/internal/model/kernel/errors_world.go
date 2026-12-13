package kernel

// The world module's rules; a class the data no longer has is ErrClassUnavailable, and a template that is no potion ErrNotUsable.
var (
	ErrMapBusy      = NewRule("map busy").Retryable() // its inbox is full this tick
	ErrNoMap        = NewRule("no map")
	ErrWorldStopped = NewRule("world stopped").Retryable()
	// the map is restarting or shutting down
	ErrNotSubscribed = NewRule("not subscribed")
	ErrCharacterDead = NewRule("you can't do that while dead")
	ErrNpcOutOfReach = NewRule("move closer")
	ErrNotAtAGate    = NewRule("you're not at a gate")
	ErrTradeNobody   = NewRule("that player isn't here, near enough or free to trade")
	ErrTradeBusy     = NewRule("one of you is in a trade already, or has an invite waiting")
	ErrNoTrade       = NewRule("that trade isn't open, or it ended")
	ErrTradeOrder    = NewRule(
		"lock your side before confirming, and both sides lock before either confirms",
	)
	ErrTradeBadOffer = NewRule(
		"an offer holds an item twice, a count below one, too many items, or gold below nothing",
	)
	ErrTradeApart               = NewRule("you are too far apart to trade")
	ErrTradeCombat              = NewRule("you can't trade in combat")
	ErrItemHeld                 = NewRule("that item is offered in an open trade")
	ErrQuestUnavailable         = NewRule("that quest isn't offered here")
	ErrQuestConditionsUnmet     = NewRule("you don't meet that quest's conditions yet")
	ErrQuestAlreadyActive       = NewRule("you have that quest already")
	ErrQuestAlreadyFinished     = NewRule("you've finished that quest")
	ErrTooManyQuests            = NewRule("you have the most active quests already")
	ErrQuestNotReady            = NewRule("that quest isn't finished yet")
	ErrHPFull                   = NewRule("your hp is already full")
	ErrPointsChanged            = NewRule("your points changed; try again")
	ErrNotEnoughPoints          = NewRule("you don't have that many points")
	ErrNoFreeReset              = NewRule("your free reset is used")
	ErrBadPoints                = NewRule("spend at least one point, and none below zero")
	ErrSkillPointsChanged       = NewRule("your skill points changed; try again")
	ErrNotEnoughSkillPoints     = NewRule("you don't have that many skill points")
	ErrSkillNotLearnable        = NewRule("your class can't learn that skill")
	ErrBadSkillPoints           = NewRule("invest at least one skill point, and none below zero")
	ErrSkillNotLearned          = NewRule("put a point in that skill first")
	ErrSkillPassive             = NewRule("a passive skill is always on")
	ErrNotInTown                = NewRule("you can't use that in town")
	ErrSkillCoolingDown         = NewRule("that skill isn't ready yet")
	ErrNotEnoughEnergy          = NewRule("not enough energy")
	ErrSkillWaiting             = NewRule("another skill is already waiting for its turn")
	ErrPromotionConditionsUnmet = NewRule("you don't meet every condition yet")
	ErrNotYourNextClass         = NewRule("this trainer can't promote you to that class")
	ErrTeleportDead             = NewRule("you can't teleport while dead")
	ErrTeleportBusy             = NewRule("you're already teleporting")
	ErrTeleportUnknownWaypoint  = NewRule("there's no such waypoint")
	ErrTeleportNotFound         = NewRule("you haven't found that waypoint yet")
	ErrNotARegion               = NewRule("only a region has channels")
	ErrSameChannel              = NewRule("you're already in that channel")
	ErrNoSuchChannel            = NewRule("that channel isn't open")
	ErrChannelFull              = NewRule("that channel is full")
	ErrSkillLocked              = NewRule("your level is too low for that skill")
	ErrBadSkillWay              = NewRule("a moving skill's way must be a unit vector and a length of 0 or more")
	ErrCantAct                  = NewRule("you can't act right now")
	ErrSilenced                 = NewRule("you can't use skills while silenced")
	ErrSkillChainNotReady       = NewRule(
		"that follow-up isn't offered now: its key's root doesn't chain to it, or its condition didn't hold",
	)
	ErrNotControlled = NewRule(
		"a break-free skill goes only while you're held: stunned, frozen, asleep, knocked down or pinned",
	)
	ErrTraitUnknown    = NewRule("that skill has no such trait")
	ErrTraitLocked     = NewRule("that trait opens once the skill reaches its last evolution")
	ErrInCombat        = NewRule("you can't change traits or looks in combat")
	ErrPouchGone       = NewRule("that pouch is gone, or the item is already taken")
	ErrPouchOutOfReach = NewRule("that pouch is too far away")
	ErrTakeBusy        = NewRule("you're still taking that, or your last pick")
)

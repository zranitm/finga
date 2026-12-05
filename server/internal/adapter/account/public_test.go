package account

import (
	"errors"
	"finga/internal/shared/failure"
	"testing"

	"finga/internal/shared/kernel"
)

// The kinds of module failure the use cases act on.
const (
	none          = ""
	unavailable   = "unavailable"    // failure.ErrUnavailable: worth waiting for
	notSubscribed = "not subscribed" // failure.ErrNotSubscribed: the world doesn't hold the stream yet
)

// Every kernel error reaches a client by its Public name, with the kind the use cases act on.
// The rows are literals, and a rule test keeps one per kernel error, so a change to PublicOf or wrap fails here.
func TestEachKernelErrorReachesTheClientByName(t *testing.T) {
	for _, tt := range []struct {
		err  error
		name string
		kind string
	}{
		// the kernel's own
		{kernel.ErrInternal, "INTERNAL", none},
		// any module
		{kernel.ErrBadID, "BAD_ID", none},
		{kernel.ErrUnknownClass, "UNKNOWN_CLASS", none},
		// account
		{kernel.ErrAccountNotFound, "ACCOUNT_NOT_FOUND", none},
		{kernel.ErrUsernameTaken, "USERNAME_TAKEN", none},
		{kernel.ErrUnauthenticated, "UNAUTHENTICATED", none},
		{kernel.ErrLoginRateLimited, "LOGIN_RATE_LIMITED", none},
		{kernel.ErrBadUsername, "BAD_USERNAME", none},
		{kernel.ErrBadPassword, "BAD_PASSWORD", none},
		{kernel.ErrSessionRace, "SESSION_RACE", none},
		{kernel.ErrBadKeyBindings, "BAD_KEY_BINDINGS", none},
		{kernel.ErrBadZoom, "BAD_ZOOM", none},
		{kernel.ErrBusy, "RATE_LIMITED", unavailable},
		// character
		{kernel.ErrCharacterNotFound, "CHARACTER_NOT_FOUND", none},
		{kernel.ErrNameTaken, "NAME_TAKEN", none},
		{kernel.ErrBadCharacterName, "BAD_CHARACTER_NAME", none},
		{kernel.ErrClassUnavailable, "CLASS_UNAVAILABLE", none},
		{kernel.ErrCharacterSlotsFull, "CHARACTER_SLOTS_FULL", none},
		{kernel.ErrBadQuest, "INTERNAL", none},
		{kernel.ErrBadSkill, "INTERNAL", none},
		{kernel.ErrBadSkillTimer, "INTERNAL", none},
		{kernel.ErrBadWaypoint, "INTERNAL", none},
		{kernel.ErrBadExplored, "INTERNAL", none},
		{kernel.ErrBadSkillBar, "BAD_SKILL_BAR", none},
		{kernel.ErrBadCheckpoint, "INTERNAL", none},
		// item
		{kernel.ErrItemNotFound, "ITEM_NOT_FOUND", none},
		{kernel.ErrSlotTaken, "SLOT_TAKEN", none},
		{kernel.ErrSlotHoldsOtherItem, "SLOT_HOLDS_OTHER_ITEM", none},
		{kernel.ErrStackFull, "STACK_FULL", none},
		{kernel.ErrEquipTabFull, "EQUIP_TAB_FULL", none},
		{kernel.ErrUseTabFull, "USE_TAB_FULL", none},
		{kernel.ErrEtcTabFull, "ETC_TAB_FULL", none},
		{kernel.ErrIdempotencyKeyReused, "IDEMPOTENCY_KEY_REUSED", none},
		{kernel.ErrBadIdempotencyKey, "BAD_ID", none},
		{kernel.ErrBadCause, "INTERNAL", none},
		{kernel.ErrBadQuantity, "BAD_QUANTITY", none},
		{kernel.ErrBadSlot, "BAD_SLOT", none},
		{kernel.ErrWrongTab, "WRONG_TAB", none},
		{kernel.ErrUnknownItem, "UNKNOWN_ITEM", none},
		{kernel.ErrBadRoll, "INTERNAL", none},
		{kernel.ErrItemWorn, "ITEM_WORN", none},
		{kernel.ErrLevelTooLow, "LEVEL_TOO_LOW", none},
		{kernel.ErrWrongClass, "WRONG_CLASS", none},
		{kernel.ErrSTRTooLow, "STR_TOO_LOW", none},
		{kernel.ErrDEXTooLow, "DEX_TOO_LOW", none},
		{kernel.ErrINTTooLow, "INT_TOO_LOW", none},
		{kernel.ErrAGITooLow, "AGI_TOO_LOW", none},
		{kernel.ErrVITTooLow, "VIT_TOO_LOW", none},
		{kernel.ErrWrongEquipSlot, "WRONG_EQUIP_SLOT", none},
		{kernel.ErrNotEquipment, "NOT_EQUIPMENT", none},
		{kernel.ErrNothingWorn, "NOTHING_WORN", none},
		{kernel.ErrBadBatchSize, "BAD_ITEM_BATCH", none},
		{kernel.ErrNotEnoughItems, "NOT_ENOUGH_ITEMS", none},
		{kernel.ErrNotUsable, "NOT_USABLE", none},
		{kernel.ErrNotAPiece, "NOT_A_PIECE", none},
		{kernel.ErrPieceCollected, "PIECE_COLLECTED", none},
		{kernel.ErrUnknownPiece, "UNKNOWN_PIECE", none},
		{kernel.ErrWrongLookSlot, "WRONG_SLOT", none},
		{kernel.ErrPieceNotCollected, "PIECE_NOT_COLLECTED", none},
		{kernel.ErrWrongWeaponKind, "WRONG_WEAPON_KIND", none},
		{kernel.ErrBadAmount, "INTERNAL", none},
		{kernel.ErrBadGoldCause, "INTERNAL", none},
		{kernel.ErrNotEnoughGold, "NOT_ENOUGH_GOLD", none},
		{kernel.ErrListingGone, "LISTING_GONE", none},
		{kernel.ErrOwnListing, "OWN_LISTING", none},
		{kernel.ErrTooManyListings, "TOO_MANY_LISTINGS", none},
		{kernel.ErrNotAWeapon, "NOT_A_WEAPON", none},
		{kernel.ErrEnhanceStale, "ENHANCE_STALE", none},
		{kernel.ErrMaxEnhanced, "MAX_ENHANCED", none},
		// social
		{kernel.ErrNotPartyLeader, "NOT_PARTY_LEADER", none},
		{kernel.ErrPartyFull, "PARTY_FULL", none},
		{kernel.ErrAlreadyInParty, "ALREADY_IN_PARTY", none},
		{kernel.ErrTargetInParty, "TARGET_IN_PARTY", none},
		{kernel.ErrNoParty, "NO_PARTY", none},
		{kernel.ErrNotPartyMember, "NOT_PARTY_MEMBER", none},
		{kernel.ErrTargetNotOnMap, "TARGET_NOT_ON_MAP", none},
		{kernel.ErrAlreadyInvited, "ALREADY_INVITED", none},
		{kernel.ErrInviteExpired, "INVITE_EXPIRED", none},
		{kernel.ErrInviteSelf, "INVITE_SELF", none},
		{kernel.ErrPvpNotPromoted, "PVP_NOT_PROMOTED", none},
		{kernel.ErrPvpAlreadyQueued, "PVP_ALREADY_QUEUED", none},
		{kernel.ErrPvpNotQueued, "PVP_NOT_QUEUED", none},
		{kernel.ErrPvpInMatch, "PVP_IN_MATCH", none},
		{kernel.ErrPvpOfferGone, "PVP_OFFER_GONE", none},
		{kernel.ErrPvpNotInMatch, "PVP_NOT_IN_MATCH", none},
		{kernel.ErrMatchNotStarted, "MATCH_NOT_STARTED", none},
		{kernel.ErrPvpUnknownMode, "PVP_UNKNOWN_MODE", none},
		{kernel.ErrPvpPartyTooBig, "PVP_PARTY_TOO_BIG", none},
		{kernel.ErrPvpPartyNotReady, "PVP_PARTY_NOT_READY", none},
		{kernel.ErrPvpPartyChanged, "PVP_PARTY_CHANGED", none},
		{kernel.ErrBadPvpBuild, "BAD_PVP_BUILD", none},
		{kernel.ErrNotOnArenaBar, "NOT_ON_ARENA_BAR", none},
		{kernel.ErrChatEmpty, "CHAT_EMPTY", none},
		{kernel.ErrChatTooLong, "CHAT_TOO_LONG", none},
		{kernel.ErrBadChatChannel, "BAD_CHAT_CHANNEL", none},
		{kernel.ErrChatNoParty, "CHAT_NO_PARTY", none},
		{kernel.ErrChatRateLimited, "CHAT_RATE_LIMITED", none},
		// world
		{kernel.ErrMapBusy, "UNAVAILABLE", unavailable},
		{kernel.ErrNoMap, "INTERNAL", none},
		{kernel.ErrWorldStopped, "UNAVAILABLE", unavailable},
		{kernel.ErrNotSubscribed, "INTERNAL", notSubscribed},
		{kernel.ErrCharacterDead, "CHARACTER_DEAD", none},
		{kernel.ErrNpcOutOfReach, "NPC_OUT_OF_REACH", none},
		{kernel.ErrNotAtAGate, "NOT_AT_A_GATE", none},
		{kernel.ErrTradeNobody, "TRADE_NOBODY", none},
		{kernel.ErrTradeBusy, "TRADE_BUSY", none},
		{kernel.ErrNoTrade, "NO_TRADE", none},
		{kernel.ErrTradeOrder, "TRADE_ORDER", none},
		{kernel.ErrTradeBadOffer, "TRADE_BAD_OFFER", none},
		{kernel.ErrTradeApart, "TRADE_APART", none},
		{kernel.ErrTradeCombat, "TRADE_IN_COMBAT", none},
		{kernel.ErrItemHeld, "ITEM_HELD", none},
		{kernel.ErrQuestUnavailable, "QUEST_UNAVAILABLE", none},
		{kernel.ErrQuestConditionsUnmet, "QUEST_CONDITIONS_UNMET", none},
		{kernel.ErrQuestAlreadyActive, "QUEST_ALREADY_ACTIVE", none},
		{kernel.ErrQuestAlreadyFinished, "QUEST_ALREADY_FINISHED", none},
		{kernel.ErrTooManyQuests, "TOO_MANY_QUESTS", none},
		{kernel.ErrQuestNotReady, "QUEST_NOT_READY", none},
		{kernel.ErrHPFull, "HP_FULL", none},
		{kernel.ErrPointsChanged, "POINTS_CHANGED", none},
		{kernel.ErrNotEnoughPoints, "NOT_ENOUGH_POINTS", none},
		{kernel.ErrNoFreeReset, "NO_FREE_RESET", none},
		{kernel.ErrBadPoints, "BAD_POINTS", none},
		{kernel.ErrSkillPointsChanged, "SKILL_POINTS_CHANGED", none},
		{kernel.ErrNotEnoughSkillPoints, "NOT_ENOUGH_SKILL_POINTS", none},
		{kernel.ErrSkillNotLearnable, "SKILL_NOT_LEARNABLE", none},
		{kernel.ErrBadSkillPoints, "BAD_SKILL_POINTS", none},
		{kernel.ErrSkillNotLearned, "SKILL_NOT_LEARNED", none},
		{kernel.ErrSkillPassive, "SKILL_PASSIVE", none},
		{kernel.ErrNotInTown, "NOT_IN_TOWN", none},
		{kernel.ErrSkillCoolingDown, "SKILL_COOLING_DOWN", none},
		{kernel.ErrNotEnoughEnergy, "NOT_ENOUGH_ENERGY", none},
		{kernel.ErrSkillWaiting, "SKILL_WAITING", none},
		{kernel.ErrPromotionConditionsUnmet, "PROMOTION_CONDITIONS_UNMET", none},
		{kernel.ErrNotYourNextClass, "NOT_YOUR_NEXT_CLASS", none},
		{kernel.ErrTeleportDead, "TELEPORT_DEAD", none},
		{kernel.ErrTeleportBusy, "TELEPORT_BUSY", none},
		{kernel.ErrNotARegion, "NOT_A_REGION", none},
		{kernel.ErrSameChannel, "SAME_CHANNEL", none},
		{kernel.ErrNoSuchChannel, "NO_SUCH_CHANNEL", none},
		{kernel.ErrChannelFull, "CHANNEL_FULL", none},
		{kernel.ErrTeleportUnknownWaypoint, "TELEPORT_UNKNOWN_WAYPOINT", none},
		{kernel.ErrTeleportNotFound, "TELEPORT_NOT_FOUND", none},
		{kernel.ErrSkillLocked, "SKILL_LOCKED", none},
		{kernel.ErrBadSkillWay, "BAD_SKILL_WAY", none},
		{kernel.ErrCantAct, "CANT_ACT", none},
		{kernel.ErrSilenced, "SILENCED", none},
		{kernel.ErrSkillChainNotReady, "SKILL_CHAIN_NOT_READY", none},
		{kernel.ErrNotControlled, "NOT_CONTROLLED", none},
		{kernel.ErrTraitUnknown, "TRAIT_UNKNOWN", none},
		{kernel.ErrInCombat, "IN_COMBAT", none},
		{kernel.ErrTraitLocked, "TRAIT_LOCKED", none},
		{kernel.ErrPouchGone, "POUCH_GONE", none},
		{kernel.ErrPouchOutOfReach, "POUCH_OUT_OF_REACH", none},
		{kernel.ErrTakeBusy, "TAKE_BUSY", none},
	} {
		t.Run(tt.err.Error(), func(t *testing.T) {
			err := wrap(tt.err)
			if got := failure.PublicOf(err).Name; got != tt.name {
				t.Errorf("reaches the client as %s, want %s", got, tt.name)
			}
			kind := none
			switch {
			case errors.Is(err, failure.ErrNotSubscribed):
				kind = notSubscribed
			case errors.Is(err, failure.ErrUnavailable):
				kind = unavailable
			}
			if kind != tt.kind {
				t.Errorf("the use cases act on %q, want %q", kind, tt.kind)
			}
		})
	}
}

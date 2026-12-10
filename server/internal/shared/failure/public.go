// Package failure is every failure a client can meet: its six-digit code, its name and a message of our own, and the mapping from what the modules fail with.
package failure

import (
	"context"
	"errors"

	"finga/internal/shared/kernel"
	"finga/pkg/transient"
)

// Public is a failure as a client sees it; Message is the server's own, never an error's text, so causes never leak.
type Public struct {
	Code    int    // six digits: the area, then the case (failures.go)
	Name    string // EQUIP_TAB_FULL: the code in source and in logs
	Message string
}

// ErrHelloRejected is a Hello the server refuses itself.
var ErrHelloRejected = errors.New("failure: hello rejected")

// ErrBadAim is an attack or a skill aimed along a yaw that isn't a finite number.
var ErrBadAim = errors.New("failure: aim is not a finite yaw")

// ErrTooManyPicks is a TakeLoot of more picks than MaxPicks.
var ErrTooManyPicks = errors.New("failure: a take of more picks than any reach holds")

// MaxPicks is the most items one TakeLoot may name.
const MaxPicks = 64

// The kinds of module failure the server acts on itself.
var (
	ErrUnavailable   = errors.New("failure: module unavailable")
	ErrNotSubscribed = errors.New("failure: the world does not hold this node's stream")
)

// ServiceError is a module's failure: what the client sees, the kind the server acts on (or nil), and the cause.
type ServiceError struct {
	Public Public
	Kind   error
	Err    error
}

func (e *ServiceError) Error() string { return e.Err.Error() }

// Unwrap exposes the kind and the cause to errors.Is and errors.As.
func (e *ServiceError) Unwrap() []error {
	if e.Kind != nil {
		return []error{e.Kind, e.Err}
	}
	return []error{e.Err}
}

// ownErrors are the server's own failures and every module's, each as the client sees it.
var ownErrors = []struct {
	err error
	pub Public
}{
	{ErrHelloRejected, Unauthenticated},
	{ErrBadAim, MalformedBody},
	{ErrTooManyPicks, MalformedBody},
	{kernel.ErrBadID, BadID},
	{kernel.ErrUnknownClass, UnknownClass},
	{kernel.ErrInternal, Internal}, // a module's own failure, as anything unexpected reads
	// account
	{kernel.ErrAccountNotFound, AccountNotFound},
	{kernel.ErrUsernameTaken, UsernameTaken},
	{kernel.ErrUnauthenticated, Unauthenticated},
	{kernel.ErrLoginRateLimited, LoginRateLimited},
	{kernel.ErrBadUsername, BadUsername},
	{kernel.ErrBadPassword, BadPassword},
	{kernel.ErrSessionRace, SessionRace},
	{kernel.ErrBadKeyBindings, BadKeyBindings},
	{kernel.ErrBadZoom, BadZoom},
	{kernel.ErrBusy, RateLimited},
	// character
	{kernel.ErrCharacterNotFound, CharacterNotFound},
	{kernel.ErrNameTaken, NameTaken},
	{kernel.ErrBadCharacterName, BadCharacterName},
	{kernel.ErrClassUnavailable, ClassUnavailable},
	{kernel.ErrCharacterSlotsFull, CharacterSlotsFull},
	{kernel.ErrBadQuest, Internal},
	{kernel.ErrBadSkill, Internal},
	{kernel.ErrBadSkillTimer, Internal},
	{kernel.ErrBadWaypoint, Internal},
	{kernel.ErrBadExplored, Internal},
	{kernel.ErrBadCheckpoint, Internal},
	{kernel.ErrBadSkillBar, BadSkillBar},
	// item
	{kernel.ErrItemNotFound, ItemNotFound},
	{kernel.ErrSlotTaken, SlotTaken},
	{kernel.ErrSlotHoldsOtherItem, SlotHoldsOtherItem},
	{kernel.ErrStackFull, StackFull},
	{kernel.ErrEquipTabFull, EquipTabFull},
	{kernel.ErrUseTabFull, UseTabFull},
	{kernel.ErrEtcTabFull, EtcTabFull},
	{kernel.ErrIdempotencyKeyReused, IdempotencyKeyReused},
	{kernel.ErrBadIdempotencyKey, BadID},
	{kernel.ErrBadCause, Internal},
	{kernel.ErrBadQuantity, BadQuantity},
	{kernel.ErrBadSlot, BadSlot},
	{kernel.ErrWrongTab, WrongTab},
	{kernel.ErrUnknownItem, UnknownItem},
	{kernel.ErrBadRoll, Internal},
	{kernel.ErrItemWorn, ItemWorn},
	{kernel.ErrLevelTooLow, LevelTooLow},
	{kernel.ErrWrongClass, WrongClass},
	{kernel.ErrSTRTooLow, STRTooLow},
	{kernel.ErrDEXTooLow, DEXTooLow},
	{kernel.ErrINTTooLow, INTTooLow},
	{kernel.ErrAGITooLow, AGITooLow},
	{kernel.ErrVITTooLow, VITTooLow},
	{kernel.ErrWrongEquipSlot, WrongEquipSlot},
	{kernel.ErrNotEquipment, NotEquipment},
	{kernel.ErrNothingWorn, NothingWorn},
	{kernel.ErrBadBatchSize, BadItemBatch},
	{kernel.ErrNotEnoughItems, NotEnoughItems},
	{kernel.ErrNotUsable, NotUsable},
	{kernel.ErrNotAPiece, NotAPiece},
	{kernel.ErrPieceCollected, PieceCollected},
	{kernel.ErrUnknownPiece, UnknownPiece},
	{kernel.ErrWrongLookSlot, WrongSlot},
	{kernel.ErrPieceNotCollected, PieceNotCollected},
	{kernel.ErrWrongWeaponKind, WrongWeaponKind},
	{kernel.ErrBadAmount, Internal},
	{kernel.ErrBadGoldCause, Internal},
	{kernel.ErrNotEnoughGold, NotEnoughGold},
	{kernel.ErrListingGone, ListingGone},
	{kernel.ErrOwnListing, OwnListing},
	{kernel.ErrTooManyListings, TooManyListings},
	{kernel.ErrNotAWeapon, NotAWeapon},
	{kernel.ErrEnhanceStale, EnhanceStale},
	{kernel.ErrMaxEnhanced, MaxEnhanced},
	// social
	{kernel.ErrNotPartyLeader, NotPartyLeader},
	{kernel.ErrPartyFull, PartyFull},
	{kernel.ErrAlreadyInParty, AlreadyInParty},
	{kernel.ErrTargetInParty, TargetInParty},
	{kernel.ErrNoParty, NoParty},
	{kernel.ErrNotPartyMember, NotPartyMember},
	{kernel.ErrTargetNotOnMap, TargetNotOnMap},
	{kernel.ErrAlreadyInvited, AlreadyInvited},
	{kernel.ErrInviteExpired, InviteExpired},
	{kernel.ErrInviteSelf, InviteSelf},
	// pvp
	{kernel.ErrPvpNotPromoted, PvpNotPromoted},
	{kernel.ErrPvpAlreadyQueued, PvpAlreadyQueued},
	{kernel.ErrPvpNotQueued, PvpNotQueued},
	{kernel.ErrPvpInMatch, PvpInMatch},
	{kernel.ErrPvpOfferGone, PvpOfferGone},
	{kernel.ErrPvpNotInMatch, PvpNotInMatch},
	{kernel.ErrMatchNotStarted, MatchNotStarted},
	{kernel.ErrPvpUnknownMode, PvpUnknownMode},
	{kernel.ErrPvpPartyTooBig, PvpPartyTooBig},
	{kernel.ErrPvpPartyNotReady, PvpPartyNotReady},
	{kernel.ErrPvpPartyChanged, PvpPartyChanged},
	{kernel.ErrBadPvpBuild, BadPvpBuild},
	{kernel.ErrNotOnArenaBar, NotOnArenaBar},
	{kernel.ErrChatEmpty, ChatEmpty},
	{kernel.ErrChatTooLong, ChatTooLong},
	{kernel.ErrBadChatChannel, BadChatChannel},
	{kernel.ErrChatNoParty, ChatNoParty},
	{kernel.ErrChatRateLimited, ChatRateLimited},
	// world
	{kernel.ErrMapBusy, Unavailable},
	{kernel.ErrNoMap, Internal},
	{kernel.ErrWorldStopped, Unavailable},
	{kernel.ErrCharacterDead, CharacterDead},
	{kernel.ErrPointsChanged, PointsChanged},
	{kernel.ErrNotEnoughPoints, NotEnoughPoints},
	{kernel.ErrNoFreeReset, NoFreeReset},
	{kernel.ErrBadPoints, BadPoints},
	{kernel.ErrSkillPointsChanged, SkillPointsChanged},
	{kernel.ErrNotEnoughSkillPoints, NotEnoughSkillPoints},
	{kernel.ErrSkillNotLearnable, SkillNotLearnable},
	{kernel.ErrBadSkillPoints, BadSkillPoints},
	{kernel.ErrSkillNotLearned, SkillNotLearned},
	{kernel.ErrSkillPassive, SkillPassive},
	{kernel.ErrNotInTown, NotInTown},
	{kernel.ErrSkillCoolingDown, SkillCoolingDown},
	{kernel.ErrNotEnoughEnergy, NotEnoughEnergy},
	{kernel.ErrSkillWaiting, SkillWaiting},
	{kernel.ErrPromotionConditionsUnmet, PromotionUnmet},
	{kernel.ErrNotYourNextClass, NotYourNextClass},
	{kernel.ErrTeleportDead, TeleportDead},
	{kernel.ErrTeleportBusy, TeleportBusy},
	{kernel.ErrNotARegion, NotARegion},
	{kernel.ErrSameChannel, SameChannel},
	{kernel.ErrNoSuchChannel, NoSuchChannel},
	{kernel.ErrChannelFull, ChannelFull},
	{kernel.ErrTeleportUnknownWaypoint, TeleportUnknownWaypoint},
	{kernel.ErrTeleportNotFound, TeleportNotFound},
	{kernel.ErrSkillLocked, SkillLocked},
	{kernel.ErrBadSkillWay, BadSkillWay},
	{kernel.ErrCantAct, CantAct},
	{kernel.ErrSilenced, Silenced},
	{kernel.ErrSkillChainNotReady, SkillChainNotReady},
	{kernel.ErrNotControlled, NotControlled},
	{kernel.ErrTraitUnknown, TraitUnknown},
	{kernel.ErrInCombat, InCombat},
	{kernel.ErrTraitLocked, TraitLocked},
	{kernel.ErrPouchGone, PouchGone},
	{kernel.ErrPouchOutOfReach, PouchOutOfReach},
	{kernel.ErrTakeBusy, TakeBusy},
	{kernel.ErrNpcOutOfReach, NpcOutOfReach},
	{kernel.ErrNotAtAGate, NotAtAGate},
	{kernel.ErrTradeNobody, TradeNobody},
	{kernel.ErrTradeBusy, TradeBusy},
	{kernel.ErrNoTrade, NoTrade},
	{kernel.ErrTradeOrder, TradeOrder},
	{kernel.ErrTradeBadOffer, TradeBadOffer},
	{kernel.ErrTradeApart, TradeApart},
	{kernel.ErrTradeCombat, TradeCombat},
	{kernel.ErrItemHeld, ItemHeld},
	{kernel.ErrQuestUnavailable, QuestUnavailable},
	{kernel.ErrQuestConditionsUnmet, QuestConditionsUnmet},
	{kernel.ErrQuestAlreadyActive, QuestAlreadyActive},
	{kernel.ErrQuestAlreadyFinished, QuestAlreadyFinished},
	{kernel.ErrTooManyQuests, TooManyQuests},
	{kernel.ErrQuestNotReady, QuestNotReady},
	{kernel.ErrHPFull, HPFull},
	{kernel.ErrNotSubscribed, Internal},
}

// PublicOf is err as a client sees it: Internal for anything unexpected, the zero Public for nil.
func PublicOf(err error) Public {
	if err == nil {
		return Public{}
	}
	if se, ok := errors.AsType[*ServiceError](err); ok {
		return se.Public
	}
	for _, row := range ownErrors {
		if errors.Is(err, row.err) {
			return row.pub
		}
	}
	if errors.Is(err, transient.ErrUnavailable) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return Unavailable // a module down or busy for now, or a call its caller abandoned or that ran out of time
	}
	return Internal
}

// IsInternal reports whether p answers an unexpected error, which the caller should log.
func IsInternal(p Public) bool { return p.Code == Internal.Code }

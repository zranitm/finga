package world

import (
	"maps"
	"slices"

	"github.com/google/uuid"

	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
)

// QuestStatus is where a character stands with a quest.
type QuestStatus uint8

// The quest statuses.
const (
	QuestActive QuestStatus = iota + 1
	QuestFinished
)

// Quest is one quest of a character's log: active with a count per objective, or finished. TimesFinished counts every completion, so a repeatable quest active again keeps it.
type Quest struct {
	Status        QuestStatus
	Progress      []int // one count per objective; nil when finished
	TimesFinished int
}

// Quests is a character's quest log by quest ID. Only its map's tick touches it; anything read off the tick, such as a checkpoint, takes a Clone.
type Quests map[string]Quest

// Clone copies the log down to each quest's counts.
func (q Quests) Clone() Quests {
	out := maps.Clone(q)
	for id, quest := range out {
		quest.Progress = slices.Clone(quest.Progress)
		out[id] = quest
	}
	return out
}

// OfferState is where a quest an NPC gives stands for one character.
type OfferState uint8

// The offer states.
const (
	OfferAvailable OfferState = iota + 1
	OfferActive
	OfferFinished // a one-time quest done
	OfferUnmet    // its conditions aren't met yet
)

// Unmet is what a character lacks to accept a quest; a zero field is met.
type Unmet struct {
	Level  int          // the least level, when the character's is lower
	Class  kernel.Class // the class asked for, when the character is another
	Quests []string     // quests to finish first
}

// QuestOffer is a quest an NPC gives, as it stands for the character.
type QuestOffer struct {
	Quest string
	State OfferState
	Unmet Unmet
}

// QuestTurnIn is an active quest an NPC takes back: Ready once every kill, talk and level objective is done; the item module counts what it asks to collect.
type QuestTurnIn struct {
	Quest string
	Ready bool
}

// NpcDialog is what an NPC offers the character now, computed from its live state.
type NpcDialog struct {
	Tick      uint64
	NPC       string
	Gives     []QuestOffer
	Takes     []QuestTurnIn
	Promotion *PromotionOffer // set when the NPC trains a class whose parent is the character's
}

func (NpcDialog) event() {}

// QuestChange is what happened to a quest of the log, for the combat channel's line.
type QuestChange uint8

// The quest changes, least telling first: when one tick holds several, the player hears the last of them in this order.
const (
	QuestProgressed QuestChange = iota + 1
	QuestAccepted
	QuestHandedIn
	QuestAbandoned
)

// QuestChanged is one quest of the player's log after a tick: Quest.Status is 0 when it left the log.
type QuestChanged struct {
	Tick   uint64
	ID     string
	Change QuestChange
	Quest  Quest
}

func (QuestChanged) event() {}

// HandInCall takes what a quest asks to collect and gives its item rewards and its pieces, for the completion-th time it is handed in; the item module hands each completion in once.
type HandInCall struct {
	Account    kernel.AccountID
	Character  kernel.CharacterID
	Quest      string
	Completion int
	Take       []gamedata.Grant
	Give       []Reward
	Pieces     []string
	Gold       int64 // the quest's gold, credited in the same transaction
}

// DebitCall takes Amount gold from a character's wallet for Cause, once per Key.
type DebitCall struct {
	Account   kernel.AccountID
	Character kernel.CharacterID
	Key       uuid.UUID
	Amount    int64
	Cause     string // the item module's gold cause
	CauseID   uuid.UUID
}

// Completion is one completion of a quest: 1 the first time it is handed in.
type Completion struct {
	Quest      string
	Completion int
}

// HandedIn is a completion the item module handed in, with what it did to the inventory and the pieces it gave the account, each new to it then.
type HandedIn struct {
	Quest      string
	Completion int
	Items      Inventory
	Pieces     []string
	Wallet     *Wallet // the gold it paid and the balance it left; nil when it paid none
}

// PiecesAdded tells the player of wardrobe pieces new to their account, as Cause gave them.
type PiecesAdded struct {
	Tick   uint64
	Pieces []string
	Cause  PieceCause
}

func (PiecesAdded) event() {}

// PieceCause is what gave the player's account a piece.
type PieceCause uint8

// The causes: a quest's hand-in, or a feat.
const (
	PieceFromQuest PieceCause = iota + 1
	PieceFromFeat
)

// FeatPiece is a piece a feat gives.
type FeatPiece struct {
	Piece string
	Feat  string
}

// Reward is one item line a hand-in gives; equipment comes one per line, with its roll.
type Reward struct {
	Template string
	Quantity int
	Stats    *progression.ItemStats
}

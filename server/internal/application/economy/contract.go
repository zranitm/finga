package economy

import (
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
)

// Actor is the character a command is for, and their account.
type Actor struct {
	Account   kernel.AccountID
	Character kernel.CharacterID
}

// MoveRequest puts an item in a slot of a tab, or swaps it with what is there.
type MoveRequest struct {
	Key    string
	ItemID kernel.ItemID
	Tab    gamedata.Tab
	Slot   int
}

// DiscardRequest destroys a whole item or part of a stack.
type DiscardRequest struct {
	Key      string
	ItemID   kernel.ItemID
	Quantity int
}

// DiscardManyRequest destroys whole items or stacks, all or none.
type DiscardManyRequest struct {
	Key     string
	ItemIDs []kernel.ItemID
}

// WardrobeRequest turns an item that holds a wardrobe piece into the piece.
type WardrobeRequest struct {
	Key    string
	ItemID kernel.ItemID
}

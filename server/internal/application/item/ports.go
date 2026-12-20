package item

import (
	"context"
	"time"

	"github.com/google/uuid"

	"finga/internal/model/gamedata"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
)

// Store is what the use cases see of persistence: a single statement goes straight to the pool, InTx only where several must land together.
type Store interface {
	InTx(ctx context.Context, fn func(uow UnitOfWork) error) error
	// Sales is the sales repository bound to the pool, stamped at this call.
	Sales() SaleClearer
	Inventory(ctx context.Context, owner kernel.CharacterID) (model.Inventory, error)
	// HandedIn finds the owner's hand-ins of the completions asked, leaving out those it has none of.
	HandedIn(ctx context.Context, owner kernel.CharacterID, asked []Completion) ([]HandIn, error)
	// Pieces lists the account's wardrobe, oldest first.
	Pieces(ctx context.Context, account kernel.AccountID) ([]model.Piece, error)
	// Look is the character's look, the zero Look when it never set one.
	Look(ctx context.Context, character kernel.CharacterID) (model.Look, error)
	// Listings is a browse of the marketplace: the open listings that pass its filters, with each item's roll.
	Listings(ctx context.Context, s model.Search) ([]model.Listing, error)
	// MyListings is the seller's open and sold listings, newest first, at most max.
	MyListings(ctx context.Context, seller kernel.CharacterID, max int) ([]model.Listing, error)
	// Waiting is what waits at Collect for the owner, oldest first, each with its roll.
	Waiting(ctx context.Context, owner kernel.CharacterID) ([]model.Item, error)
	// ExpiredListings are the open listings past their expiry at now, oldest first, with their sellers.
	ExpiredListings(ctx context.Context, now time.Time, limit int) ([]ExpiredListing, error)
	// OpenSales is the character's open sales, newest first, at most max, each with the roll of the item sold.
	OpenSales(ctx context.Context, owner kernel.CharacterID, max int) ([]model.ShopSale, error)
	// Charged is what a cause made of the character's wallet: the gold it moved and the balance it left; false when the cause hasn't moved any.
	Charged(
		ctx context.Context,
		character kernel.CharacterID,
		cause model.GoldCause,
		id uuid.UUID,
	) (model.Wallet, bool, error)
	// PruneKeys deletes at most limit idempotency keys made before the time, and says how many.
	PruneKeys(ctx context.Context, before time.Time, limit int) (int64, error)
	// PrunePublished deletes at most limit outbox events published before the time, and says how many.
	PrunePublished(ctx context.Context, before time.Time, limit int) (int64, error)
	// PruneUnpublished deletes at most limit outbox events made before the time that no relay sent, and says how many.
	PruneUnpublished(ctx context.Context, before time.Time, limit int) (int64, error)
	// Unpublished is how many outbox events wait for a relay.
	Unpublished(ctx context.Context) (int64, error)
}

// UnitOfWork is everything bound to one transaction.
type UnitOfWork interface {
	Items() Repository
	Events() EventRepository
	Notices() Notices
	Idempotency() Idempotency
	HandIns() HandIns
	Wardrobe() Wardrobe
	Wallets() Wallets
	Sales() Sales
	Market() Market
	Tries() Tries
	// Savepoint runs fn; when fn fails, everything it wrote is undone and the transaction carries on.
	Savepoint(ctx context.Context, fn func() error) error
}

// Repository reads and writes the items table; owned methods put the owner in the WHERE clause.
type Repository interface {
	// LockInventory takes the owner's lock so two changes can't pick one empty slot, then locks its inventory and worn rows in ID order.
	LockInventory(ctx context.Context, owner kernel.CharacterID) ([]model.Item, error)
	LockOwned(ctx context.Context, id kernel.ItemID, owner kernel.CharacterID) (model.Item, error)
	// RecordStarterGrant records that owner got its starter kit; false when it already had.
	RecordStarterGrant(ctx context.Context, owner kernel.CharacterID) (bool, error)
	Insert(ctx context.Context, it model.Item) error
	// AddRoll gives an existing item the roll it lacks.
	AddRoll(ctx context.Context, id kernel.ItemID, stats progression.ItemStats) error
	SetQuantity(ctx context.Context, id kernel.ItemID, quantity int) error
	// SetSlot puts an item in an inventory slot, taking it off if it was worn.
	SetSlot(ctx context.Context, id kernel.ItemID, tab gamedata.Tab, slot int) error
	// Restore puts a destroyed item back in an inventory slot, with its quantity.
	Restore(ctx context.Context, id kernel.ItemID, tab gamedata.Tab, slot, quantity int) error
	SetEquipped(ctx context.Context, id kernel.ItemID, equipSlot string) error
	Destroy(ctx context.Context, id kernel.ItemID) error
	// NextRevision counts one more change to the owner's inventory and returns the count.
	NextRevision(ctx context.Context, owner kernel.CharacterID) (uint64, error)
	// RollOf is the roll an item has, nil when it has none; a destroyed item keeps its roll.
	RollOf(ctx context.Context, id kernel.ItemID) (*progression.ItemStats, error)
	// SetEnhancement sets a weapon's level.
	SetEnhancement(ctx context.Context, id kernel.ItemID, level int) error
}

// Tries keeps every forge try with its chances and rolls.
type Tries interface {
	Record(ctx context.Context, t model.EnhanceTry) error
}

// EventRepository appends to the item history.
type EventRepository interface {
	Append(ctx context.Context, e model.Event) error
}

// Notices tells other services about item changes, in the change's transaction.
type Notices interface {
	Send(ctx context.Context, n model.Notice) error
}

// Idempotency runs a command once per key and replays its Changes; one key with another fingerprint is ErrKeyReused.
type Idempotency interface {
	Run(
		ctx context.Context,
		owner kernel.AccountID,
		scope, key string,
		fingerprint []byte,
		fn func() (Changes, error),
	) (Changes, error)
	// Lock takes the lock Run takes for key, until the transaction ends.
	Lock(ctx context.Context, owner kernel.AccountID, scope, key string) error
}

// HandIns keeps each completion of a quest handed in, for good.
type HandIns interface {
	// Claim takes the owner's inventory lock, so a second hand-in of a completion waits for the first to commit, then finds the completion's record if there is one.
	Claim(ctx context.Context, owner kernel.CharacterID, c Completion) (HandIn, bool, error)
	Record(ctx context.Context, owner kernel.CharacterID, h HandIn) error
}

// Wardrobe keeps each account's pieces and each character's look.
type Wardrobe interface {
	// Add puts piece in the account's wardrobe, from item; false when it has it.
	Add(ctx context.Context, account kernel.AccountID, piece string, item kernel.ItemID) (bool, error)
	// Grant puts g's piece in the account's wardrobe for its cause; false when it has it.
	Grant(ctx context.Context, account kernel.AccountID, g model.PieceGrant) (bool, error)
	// Collected is which of pieces the account has.
	Collected(ctx context.Context, account kernel.AccountID, pieces []string) ([]string, error)
	// LockLook reads the character's look for a change in this transaction, the zero Look when it has none.
	LockLook(ctx context.Context, character kernel.CharacterID) (model.Look, error)
	// SetLook stores the character's look, one revision on, and returns it.
	SetLook(ctx context.Context, character kernel.CharacterID, look model.Look) (model.Look, error)
}

// Wallets keeps each character's gold and its history.
type Wallets interface {
	// Credit adds amount to the character's balance, opening the wallet, and returns the balance after.
	Credit(ctx context.Context, owner kernel.CharacterID, amount int64) (int64, error)
	// Debit takes amount from the balance and returns the balance after; model.ErrNotEnoughGold when the wallet holds less.
	Debit(ctx context.Context, owner kernel.CharacterID, amount int64) (int64, error)
	// Append adds one line to the wallet's history and returns its id, which is the revision of the balance it left: the wallet row's lock orders a character's events, so it only grows.
	Append(ctx context.Context, e model.WalletEvent) (int64, error)
}

// SaleClearer is the one sales write that is a single statement.
type SaleClearer interface {
	// ClearAll clears every open sale of the character.
	ClearAll(ctx context.Context, owner kernel.CharacterID) error
}

// Sales keeps what a character sold to a shop, for the buy-back list.
type Sales interface {
	SaleClearer
	// Record keeps a sale, open.
	Record(ctx context.Context, s model.ShopSale) error
	// LockOpen locks the character's open sale; model.ErrNotFound when there is none, as when it was bought back, cleared or is another's.
	LockOpen(ctx context.Context, id uuid.UUID, owner kernel.CharacterID) (model.ShopSale, error)
	// Close ends an open sale: bought back, or cleared.
	Close(ctx context.Context, id uuid.UUID, state model.SaleState) error
	// Trim clears the open sales past the newest keep.
	Trim(ctx context.Context, owner kernel.CharacterID, keep int) error
}

// ExpiredListing is a listing the sweeper may expire, and whose inventory it takes first.
type ExpiredListing struct {
	ID     uuid.UUID
	Seller kernel.CharacterID
}

// Market keeps the marketplace's listings, and moves the items they offer between locations.
type Market interface {
	// Insert keeps a listing, open.
	Insert(ctx context.Context, l model.Listing) error
	// CountOpen is how many open listings the seller has.
	CountOpen(ctx context.Context, seller kernel.CharacterID) (int, error)
	// Lock locks a listing, whatever its state; model.ErrListingGone when there is none.
	Lock(ctx context.Context, id uuid.UUID) (model.Listing, error)
	// Sell closes an open listing as sold to buyer, with the fee its sale destroyed.
	Sell(ctx context.Context, id uuid.UUID, buyer kernel.CharacterID, at time.Time, fee int64) error
	// Close closes an open listing as cancelled or expired.
	Close(ctx context.Context, id uuid.UUID, state model.ListingState) error
	// LockItem locks an item in a location (inventory, listed or collect); model.ErrNotFound when it isn't there.
	LockItem(ctx context.Context, id kernel.ItemID, location string) (model.Item, error)
	// LockCollect locks what waits at Collect for owner, oldest first.
	LockCollect(ctx context.Context, owner kernel.CharacterID) ([]model.Item, error)
	// InsertListed adds the listed part of a split stack.
	InsertListed(ctx context.Context, it model.Item) error
	// SetListed moves an item to the listed location, out of its slot.
	SetListed(ctx context.Context, id kernel.ItemID) error
	// SetCollect moves an item to the collect location.
	SetCollect(ctx context.Context, id kernel.ItemID) error
	// Hand puts an item in an inventory slot of owner, as a sale gives it to a buyer.
	Hand(ctx context.Context, id kernel.ItemID, owner kernel.CharacterID, tab gamedata.Tab, slot int) error
}

// Content is what the use cases need from game data.
type Content interface {
	Item(id string) (gamedata.Item, bool)
	Items() []gamedata.Item
	Class(id kernel.Class) (gamedata.Class, bool)
	StartClass() gamedata.Class
	EquipSlots() []gamedata.EquipSlot
	EquipSlot(id string) (gamedata.EquipSlot, bool)
	Piece(id string) (gamedata.Piece, bool)
	Economy() gamedata.Economy
	Enhance() gamedata.Enhance
	PieceIn(item string) (gamedata.Piece, bool)
}

// Push tells the character on their own, beside the answer to their command; it never blocks, and says whether they were there to hear it.
type Push interface {
	Push(to kernel.Address, d Delivery) bool
}

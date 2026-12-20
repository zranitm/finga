package instance

import (
	"context"
	"time"

	"github.com/google/uuid"

	"finga/internal/application/world/loot"
	"finga/internal/model/kernel"
	model "finga/internal/model/world"
)

// Sink is where a map sends a player's events. Send must not block; false drops the player.
type Sink interface {
	Send(tick uint64, e any) bool
	// Stream is what the sink sends on; a tick's frame goes once to each stream, for all its players.
	Stream() Stream
}

// Stream carries the frames of every player on it. SendFrame must not block; it returns the characters it could not reach, whom the map drops.
type Stream interface {
	SendFrame(f *model.Frame, to []model.Recipient) (refused []kernel.CharacterID)
}

// Checkpoints takes a map's checkpoints to save; Put must not block or lose one, though a newer one may replace it.
type Checkpoints interface {
	Put(cp model.Checkpoint)
}

// Dest is where a hand-off goes: a map's, a region's or a match's instance by its id. In a region it's channel Channel when that's open with room, else the World's pick; a switch lands in Channel past its cap, as it checked the room when it began.
type Dest struct {
	ID      string
	Channel int // a region's; 0, the World picks
	Switch  bool
	Paired  bool // through a gate between a region and a place below: Channel, opened if it's closed
}

// Mover moves a player to another instance; it must not block the calling tick.
type Mover interface {
	Transfer(from *Instance, p model.Player, sink Sink, dest Dest)
	// Dropped tells of a player the map removed because its sink failed.
	Dropped(from *Instance, id kernel.CharacterID, conn string)
}

// Equipment is the item module's equip and unequip, called from the item-call pool, never inside a tick; a failure that is no rule is transient.ErrUnavailable.
type Equipment interface {
	Equip(ctx context.Context, c model.EquipCall) (model.Equipped, error)
	Unequip(ctx context.Context, c model.UnequipCall) (model.Equipped, error)
	Enhance(ctx context.Context, c model.EnhanceCall) (model.Enhancing, error)
}

// HandIns is the item module's hand-in, called from the item-call pool, never inside a tick; a failure that is no rule is transient.ErrUnavailable.
type HandIns interface {
	HandIn(ctx context.Context, c model.HandInCall) (model.HandedIn, error)
}

// Wallet is the item module's gold, called from the item-call pool, never inside a tick; a failure that is no rule is transient.ErrUnavailable, and one the wallet can't cover is kernel.ErrNotEnoughGold.
type Wallet interface {
	Debit(ctx context.Context, c model.DebitCall) (model.Wallet, error)
	// Charged is what the cause with that key moved in the character's wallet; false when it moved none, as a charge made and never answered is found.
	Charged(ctx context.Context, id kernel.CharacterID, cause string, key uuid.UUID) (model.Wallet, bool, error)
}

// Feats is the item module's grant of feats' pieces to an account, a piece it has already changing nothing, called from the item-call pool, never inside a tick; a failure that is no rule is transient.ErrUnavailable.
type Feats interface {
	GrantFeatPieces(ctx context.Context, account kernel.AccountID, pieces []model.FeatPiece) ([]model.FeatPiece, error)
}

// Gifts is the item module's gift of one item under its own key, called from the item-call pool, never inside a tick; a failure that is no rule is transient.ErrUnavailable.
type Gifts interface {
	Give(ctx context.Context, c model.GiftCall) (model.Gift, error)
}

// Looks is the item module's look, called from the item-call pool, never inside a tick; a failure that is no rule is transient.ErrUnavailable.
type Looks interface {
	SetLook(ctx context.Context, c model.LookCall) (model.Look, error)
}

// Potions is the item module's use of an item, called from the item-call pool, never inside a tick; a failure that is no rule is transient.ErrUnavailable.
// replayed is true when an earlier call under the key took the item.
type Potions interface {
	Use(ctx context.Context, c model.UseCall) (inv model.Inventory, replayed bool, err error)
}

// Shopping is the item module's shop calls, made from the item-call pool, never inside a tick; a failure that is no rule is transient.ErrUnavailable.
type Shopping interface {
	Buy(ctx context.Context, c model.ShopCall) (model.ShopResult, error)
	Sell(ctx context.Context, c model.ShopCall) (model.ShopResult, error)
	BuyBack(ctx context.Context, c model.ShopCall) (model.ShopResult, error)
	Sales(ctx context.Context, character kernel.CharacterID) ([]model.ShopSale, error)
	List(ctx context.Context, c model.ShopCall) (model.ShopResult, error)
	Unlist(ctx context.Context, c model.ShopCall) (model.ShopResult, error)
	MarketBuy(ctx context.Context, c model.ShopCall) (model.ShopResult, error)
	Collect(ctx context.Context, c model.ShopCall) (model.ShopResult, error)
	Search(ctx context.Context, s model.MarketSearch) ([]model.Listing, error)
	Mine(ctx context.Context, character kernel.CharacterID) (model.MarketMine, error)
}

// Trading is the item module's side of a trade, called from the item-call pool, never inside a tick; a failure that is no rule is transient.ErrUnavailable.
type Trading interface {
	// Offered is what the character holds of the items asked, a count of a stack, as the other side will see it; it is an item rule's error when one isn't theirs, is worn or is short, and kernel.ErrNotEnoughGold when the wallet holds less than gold.
	Offered(ctx context.Context, who kernel.CharacterID, asked []model.TradeAsk, gold int64) ([]model.TradeItem, error)
	// Swap gives each side what the other offered, all or nothing, once under the call's key.
	Swap(ctx context.Context, c model.TradeCall) (model.Traded, error)
}

// Notifier tells a player on any map of something that happened to them elsewhere, as a sale of their listing: it finds where they are, and a player not online hears at the next login.
type Notifier interface {
	Sold(n model.SoldNotice)
}

// Results takes a match's outcome; Ended must not block.
type Results interface {
	Ended(r model.MatchResult)
}

// Observer sees each tick's duration against its budget, and how many drops each grant call carries.
type Observer interface {
	TickRan(mapID string, channel int, took, budget time.Duration)
	loot.Observer
}

// Parties answers party questions from inside a tick, and takes what the map saw of a member.
type Parties interface {
	// Party is a character's party, the zero one without.
	Party(id kernel.CharacterID) model.Party
	Update(u model.MemberUpdate)
	// Epoch changes when the party stream subscribes again, after which the map tells every player's state again.
	Epoch() uint64
}

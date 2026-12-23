package economy

import (
	"context"

	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
)

// World is the world module as the economy asks it.
type World interface {
	// Near is nil when the character is alive on their map, through the connection, within reach of the NPC, which keeps the role's counter; ErrNpcOutOfReach when it stands too far, is on another map, is none or keeps another, and ErrCharacterDead for the dead. The map judges it on its tick.
	Near(ctx context.Context, who Actor, npc string, role Role) error
	// Held is whether the character offered any of items in an open trade, which no command may touch until it ends.
	Held(character kernel.CharacterID, items ...kernel.ItemID) bool
}

// Items is the item module as the economy calls it; each call is one transaction there, and the item module tells the character what it changed.
type Items interface {
	Move(ctx context.Context, actor Actor, r MoveRequest) error
	Discard(ctx context.Context, actor Actor, r DiscardRequest) error
	DiscardMany(ctx context.Context, actor Actor, r DiscardManyRequest) error
	AddToWardrobe(ctx context.Context, actor Actor, r WardrobeRequest) error
	Sales(ctx context.Context, actor Actor) ([]ShopSale, error)
	Buy(ctx context.Context, actor Actor, r ShopBuyRequest) error
	Sell(ctx context.Context, actor Actor, r ShopSellRequest) error
	BuyBack(ctx context.Context, actor Actor, r BuyBackRequest) error
	Search(ctx context.Context, s MarketSearch) ([]Listing, error)
	Mine(ctx context.Context, seller kernel.CharacterID) (MarketMine, error)
	List(ctx context.Context, actor Actor, r ListRequest) error
	Unlist(ctx context.Context, actor Actor, r UnlistRequest) error
	MarketBuy(ctx context.Context, actor Actor, r MarketBuyRequest) error
	Collect(ctx context.Context, actor Actor, r CollectRequest) error
}

// Content is the game data as the economy reads it: what an NPC sells, and at what price.
type Content interface {
	NPC(id string) (gamedata.NPC, bool)
	Item(id string) (gamedata.Item, bool)
}

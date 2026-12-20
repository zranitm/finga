package item

import (
	"context"
	"log/slog"

	model "finga/internal/model/item"
	"finga/internal/model/kernel"
)

// Deps are what NewModuleOver builds a Module over.
type Deps struct {
	Store   Store
	Content Content
	Logger  *slog.Logger
	Dice    Dice // nil for a Module whose calls never roll
}

// NewModuleOver gives the external tests a Module over a store, with no dice check.
func NewModuleOver(d Deps) *Module { return newModule(d.Store, d.Content, d.Logger, d.Dice) }

// The methods below give the external tests the use cases on the model's own types, as the Module's calls take them after their conversions.

// AddDrop is Add on a checked input.
func (m *Module) AddDrop(ctx context.Context, actor Actor, in AddInput) (Result, error) {
	return m.addDrop(ctx, actor, in)
}

// AddDrops is AddMany on checked inputs.
func (m *Module) AddDrops(ctx context.Context, actor Actor, drops []AddInput) (Batch, error) {
	return m.addDrops(ctx, actor, drops)
}

// HandInLines is HandIn on checked lines.
func (m *Module) HandInLines(ctx context.Context, actor Actor, in HandInInput) (Result, error) {
	return m.handInLines(ctx, actor, in)
}

// HandedInRows is HandedIn with the rows as they are kept.
func (m *Module) HandedInRows(ctx context.Context, owner kernel.CharacterID, asked []Completion) ([]HandIn, error) {
	return m.handedIn(ctx, owner, asked)
}

// GrantPieceRows is GrantPieces on the model's grants.
func (m *Module) GrantPieceRows(
	ctx context.Context,
	account kernel.AccountID,
	grants []model.PieceGrant,
) ([]model.PieceGrant, error) {
	return m.grantPieces(ctx, account, grants)
}

// Swap is Trade with each side's reply as it is kept.
func (m *Module) Swap(ctx context.Context, in TradeRequest) (Changes, Changes, error) {
	return m.tradeOnce(ctx, in)
}

// Pieces is the account's wardrobe as the model keeps it.
func (m *Module) Pieces(ctx context.Context, account kernel.AccountID) ([]model.Piece, error) {
	return m.store.Pieces(ctx, account)
}

// OpenSales is the character's open sales as the model keeps them.
func (m *Module) OpenSales(ctx context.Context, owner kernel.CharacterID) ([]model.ShopSale, error) {
	return m.store.OpenSales(ctx, owner, m.content.Economy().Buyback)
}

// Listings is a browse on the model's search.
func (m *Module) Listings(ctx context.Context, s model.Search) ([]model.Listing, error) {
	return m.listings(ctx, s)
}

// MyListings is the seller's listings as the model keeps them.
func (m *Module) MyListings(ctx context.Context, seller kernel.CharacterID) ([]model.Listing, error) {
	return m.myListings(ctx, seller)
}

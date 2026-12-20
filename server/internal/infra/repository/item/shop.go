package item

import (
	"context"

	"github.com/google/uuid"

	"finga/internal/infra/repository/item/internal/db"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/pkg/dbx"
)

type sales struct {
	q   *db.Queries
	now dbx.Stamp
}

// RecordSale keeps a sale, open.
func (s sales) RecordSale(ctx context.Context, sale model.ShopSale) error {
	return s.q.InsertShopSale(ctx, db.InsertShopSaleParams{
		ID:          sale.ID,
		KeyID:       sale.Key,
		CharacterID: uuid.UUID(sale.Owner),
		ItemID:      uuid.UUID(sale.Item),
		TemplateID:  sale.Template,
		Quantity:    int32(sale.Quantity), //nolint:gosec // quantities are small
		Price:       sale.Price,
		SoldAt:      sale.SoldAt,
		Now:         s.now,
	})
}

// LockOpenSale locks the owner's open sale; no row otherwise, which is model.ErrNotFound.
func (s sales) LockOpenSale(ctx context.Context, id uuid.UUID, owner kernel.CharacterID) (model.ShopSale, error) {
	row, err := s.q.LockOpenShopSale(ctx, db.LockOpenShopSaleParams{ID: id, CharacterID: uuid.UUID(owner)})
	if err != nil {
		return model.ShopSale{}, err
	}
	return saleOf(row), nil
}

// CloseSale ends an open sale.
func (s sales) CloseSale(ctx context.Context, id uuid.UUID, state model.SaleState) error {
	n, err := s.q.SetShopSaleState(ctx, db.SetShopSaleStateParams{ID: id, State: string(state), Now: s.now})
	return dbx.RowsOrNotFound(n, err)
}

// TrimSales clears the open sales past the newest keep.
func (s sales) TrimSales(ctx context.Context, owner kernel.CharacterID, keep int) error {
	_, err := s.q.TrimOpenShopSales(
		ctx,
		db.TrimOpenShopSalesParams{CharacterID: uuid.UUID(owner), Max: int32(keep), Now: s.now},
	) //nolint:gosec // the buy-back's length is small
	return err
}

// ClearSales clears every open sale of the owner.
func (s sales) ClearSales(ctx context.Context, owner kernel.CharacterID) error {
	_, err := s.q.CloseOpenShopSales(ctx, db.CloseOpenShopSalesParams{CharacterID: uuid.UUID(owner), Now: s.now})
	return failures.Classify(err)
}

func saleOf(r db.ShopSale) model.ShopSale {
	return model.ShopSale{
		ID:       r.ID,
		Key:      r.KeyID,
		Owner:    kernel.CharacterID(r.CharacterID),
		Item:     kernel.ItemID(r.ItemID),
		Template: r.TemplateID,
		Quantity: int(r.Quantity),
		Price:    r.Price,
		SoldAt:   r.SoldAt,
	}
}

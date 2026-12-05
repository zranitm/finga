package item

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	application "finga/internal/application/item"
	model "finga/internal/model/item"
	"finga/internal/repository/item/internal/db"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
	"finga/pkg/dbx"
)

type market struct {
	q   *db.Queries
	now dbx.Stamp
}

// Insert keeps a listing, open.
func (m market) Insert(ctx context.Context, l model.Listing) error {
	return m.q.InsertListing(ctx, db.InsertListingParams{
		ID: l.ID, SellerID: uuid.UUID(l.Seller), ItemID: uuid.UUID(l.Item), TemplateID: l.Template,
		Quantity: int32(l.Quantity), //nolint:gosec // quantities are small
		Price:    l.Price, Kind: string(l.Kind),
		MinLevel: int32(l.Level), Stars: int32(l.Stars), //nolint:gosec // levels and stars are small
		Class: string(l.Class), Name: l.Name, ListedAt: l.ListedAt, ExpiresAt: l.Expires, Now: m.now,
	})
}

// CountOpen is how many open listings the seller has.
func (m market) CountOpen(ctx context.Context, seller kernel.CharacterID) (int, error) {
	n, err := m.q.CountOpenListings(ctx, uuid.UUID(seller))
	return int(n), err
}

// Lock locks a listing; no row is model.ErrListingGone.
func (m market) Lock(ctx context.Context, id uuid.UUID) (model.Listing, error) {
	row, err := m.q.LockListing(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Listing{}, model.ErrListingGone
	}
	if err != nil {
		return model.Listing{}, err
	}
	return listingOf(row), nil
}

// Sell closes an open listing as sold.
func (m market) Sell(ctx context.Context, id uuid.UUID, buyer kernel.CharacterID, at time.Time, fee int64) error {
	b := uuid.UUID(buyer)
	n, err := m.q.SellListing(ctx, db.SellListingParams{ID: id, BuyerID: &b, SoldAt: &at, Fee: fee, Now: m.now})
	return dbx.RowsOrNotFound(n, err)
}

// Close closes an open listing as cancelled or expired.
func (m market) Close(ctx context.Context, id uuid.UUID, state model.ListingState) error {
	n, err := m.q.CloseListing(ctx, db.CloseListingParams{ID: id, State: string(state), Now: m.now})
	return dbx.RowsOrNotFound(n, err)
}

// LockItem locks an item in a location; no row is model.ErrNotFound.
func (m market) LockItem(ctx context.Context, id kernel.ItemID, location string) (model.Item, error) {
	row, err := m.q.LockItemIn(ctx, db.LockItemInParams{ID: uuid.UUID(id), Location: location})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Item{}, model.ErrNotFound
	}
	if err != nil {
		return model.Item{}, err
	}
	items, err := withRolls(ctx, m.q, []db.Item{row})
	if err != nil {
		return model.Item{}, err
	}
	return items[0], nil
}

// LockCollect locks what waits at Collect.
func (m market) LockCollect(ctx context.Context, owner kernel.CharacterID) ([]model.Item, error) {
	rows, err := m.q.LockCollect(ctx, uuid.UUID(owner))
	if err != nil {
		return nil, err
	}
	return withRolls(ctx, m.q, rows)
}

// InsertListed adds the listed part of a split stack.
func (m market) InsertListed(ctx context.Context, it model.Item) error {
	return m.q.InsertListedItem(ctx, db.InsertListedItemParams{ID: uuid.UUID(it.ID), TemplateID: it.TemplateID, OwnerID: uuid.UUID(it.Owner), Quantity: int32(it.Quantity), Now: m.now}) //nolint:gosec // quantities are small
}

// SetListed moves an item to the listed location.
func (m market) SetListed(ctx context.Context, id kernel.ItemID) error {
	n, err := m.q.SetListed(ctx, db.SetListedParams{ID: uuid.UUID(id), Now: m.now})
	return dbx.RowsOrNotFound(n, err)
}

// SetCollect moves an item to the collect location.
func (m market) SetCollect(ctx context.Context, id kernel.ItemID) error {
	n, err := m.q.SetCollect(ctx, db.SetCollectParams{ID: uuid.UUID(id), Now: m.now})
	return dbx.RowsOrNotFound(n, err)
}

// Hand puts an item in an inventory slot of owner.
func (m market) Hand(ctx context.Context, id kernel.ItemID, owner kernel.CharacterID, tab gamedata.Tab, slot int) error {
	t, s := string(tab), int32(slot) //nolint:gosec // slots are small
	n, err := m.q.HandItem(ctx, db.HandItemParams{ID: uuid.UUID(id), OwnerID: uuid.UUID(owner), Tab: &t, Slot: &s, Now: m.now})
	return dbx.RowsOrNotFound(n, err)
}

func listingOf(r db.Listing) model.Listing {
	l := model.Listing{
		ID: r.ID, Seller: kernel.CharacterID(r.SellerID), Item: kernel.ItemID(r.ItemID), Template: r.TemplateID, Quantity: int(r.Quantity), Price: r.Price,
		Kind: model.Kind(r.Kind), Level: int(r.MinLevel), Stars: int(r.Stars), Class: kernel.Class(r.Class), Name: r.Name,
		State: model.ListingState(r.State), ListedAt: r.ListedAt, Expires: r.ExpiresAt, SoldAt: r.SoldAt, Fee: r.Fee,
	}
	if r.BuyerID != nil {
		b := kernel.CharacterID(*r.BuyerID)
		l.Buyer = &b
	}
	return l
}

// withListedRolls gives each listing the roll of the item it offers.
func withListedRolls(ctx context.Context, q *db.Queries, rows []db.Listing) ([]model.Listing, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ItemID)
	}
	rolls, err := q.ListRolls(ctx, ids)
	if err != nil {
		return nil, err
	}
	byItem := make(map[uuid.UUID]*progression.ItemStats, len(rolls))
	for _, r := range rolls {
		byItem[r.ItemID] = statsOf(r)
	}
	levels, err := q.ListEnhancements(ctx, ids)
	if err != nil {
		return nil, err
	}
	enhanced := make(map[uuid.UUID]int, len(levels))
	for _, e := range levels {
		enhanced[e.ID] = int(e.Enhancement)
	}
	out := make([]model.Listing, 0, len(rows))
	for _, r := range rows {
		l := listingOf(r)
		l.Stats = byItem[r.ItemID]
		l.Enhancement = enhanced[r.ItemID]
		out = append(out, l)
	}
	return out, nil
}

// Listings is a browse of the open listings.
func (p *Postgres) Listings(ctx context.Context, s model.Search) ([]model.Listing, error) {
	kinds := make([]string, 0, len(s.Kinds))
	for _, k := range s.Kinds {
		kinds = append(kinds, string(k))
	}
	sort := string(s.Sort)
	if sort == "" {
		sort = string(model.SortNewest)
	}
	var out []model.Listing
	err := dbx.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		rows, err := q.SearchListings(ctx, db.SearchListingsParams{
			Now: time.Now(), Kinds: kinds, Name: strings.ToLower(s.Name),
			MinLevel: int32(s.MinLevel), MaxLevel: int32(s.MaxLevel), MinStars: int32(s.MinStars), MaxStars: int32(s.MaxStars), //nolint:gosec // levels and stars are small
			Class: string(s.Class), MinPrice: s.MinPrice, MaxPrice: s.MaxPrice, Stat: s.Stat, MinStat: int32(s.MinStat), MinEnhancement: int32(s.MinEnhancement), Sort: sort, //nolint:gosec // a stat and a level are small
			PageSize: int32(s.PageSize), PageOffset: int32(s.Page * s.PageSize), //nolint:gosec // a page is small
		})
		if err != nil {
			return err
		}
		out, err = withListedRolls(ctx, q, rows)
		return err
	}, dbx.Observed(p.obs))
	if err != nil {
		return nil, failures.Classify(err)
	}
	return out, nil
}

// MyListings is the seller's open and sold listings, newest first.
func (p *Postgres) MyListings(ctx context.Context, seller kernel.CharacterID, max int) ([]model.Listing, error) {
	var out []model.Listing
	err := dbx.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		rows, err := q.ListSellerListings(ctx, db.ListSellerListingsParams{SellerID: uuid.UUID(seller), Max: int32(max)}) //nolint:gosec // a page is small
		if err != nil {
			return err
		}
		out, err = withListedRolls(ctx, q, rows)
		return err
	}, dbx.Observed(p.obs))
	if err != nil {
		return nil, failures.Classify(err)
	}
	return out, nil
}

// ExpiredListings are the open listings past their expiry.
func (p *Postgres) ExpiredListings(ctx context.Context, now time.Time, limit int) ([]application.ExpiredListing, error) {
	var out []application.ExpiredListing
	err := dbx.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		rows, err := db.New(tx).ListExpired(ctx, db.ListExpiredParams{ExpiresAt: now, Limit: int32(limit)}) //nolint:gosec // a batch is small
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, application.ExpiredListing{ID: r.ID, Seller: kernel.CharacterID(r.SellerID)})
		}
		return nil
	}, dbx.Observed(p.obs))
	if err != nil {
		return nil, failures.Classify(err)
	}
	return out, nil
}

// Waiting is what waits at Collect for the owner.
func (p *Postgres) Waiting(ctx context.Context, owner kernel.CharacterID) ([]model.Item, error) {
	var out []model.Item
	err := dbx.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		rows, err := q.ListCollect(ctx, uuid.UUID(owner))
		if err != nil {
			return err
		}
		out, err = withRolls(ctx, q, rows)
		return err
	}, dbx.Observed(p.obs))
	if err != nil {
		return nil, failures.Classify(err)
	}
	return out, nil
}

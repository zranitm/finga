package item

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"finga/internal/infra/repository/item/internal/db"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/pkg/dbx"
)

type wallets struct {
	q   *db.Queries
	now dbx.Stamp
}

// Credit adds to the balance, opening the wallet on the first credit.
func (w wallets) Credit(ctx context.Context, owner kernel.CharacterID, amount int64) (int64, error) {
	return w.q.CreditWallet(ctx, db.CreditWalletParams{CharacterID: uuid.UUID(owner), Amount: amount, Now: w.now})
}

// Debit takes from the balance when it holds that much.
func (w wallets) Debit(ctx context.Context, owner kernel.CharacterID, amount int64) (int64, error) {
	balance, err := w.q.DebitWallet(
		ctx,
		db.DebitWalletParams{CharacterID: uuid.UUID(owner), Amount: amount, Now: w.now},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, kernel.ErrNotEnoughGold
	}
	return balance, err
}

// Append adds one line to the wallet's history and returns its id, the revision of the balance it left.
func (w wallets) Append(ctx context.Context, e model.WalletEvent) (int64, error) {
	p := db.InsertWalletEventParams{
		CharacterID: uuid.UUID(e.Character), Delta: e.Delta, BalanceAfter: e.BalanceAfter, CauseType: string(e.Cause),
		OccurredAt: e.OccurredAt, Now: w.now,
	}
	if e.CauseID != uuid.Nil {
		id := e.CauseID
		p.CauseID = &id
	}
	return w.q.InsertWalletEvent(ctx, p)
}

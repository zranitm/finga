package item

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"

	model "finga/internal/model/item"
	"finga/internal/shared/kernel"
	"finga/pkg/idempotency"
)

const (
	scopeDebit = "item.debit"
)

// GoldInput moves gold: a credit adds Amount to the wallet, a debit takes it.
type GoldInput struct {
	Key     string // idempotency key
	Amount  int64
	Cause   model.GoldCause
	CauseID uuid.UUID // the drop, quest, trade or listing; nil for none
}

func (in GoldInput) fingerprint(c kernel.CharacterID, op string) []byte {
	return idempotency.Fingerprint(
		"item."+op+"/1",
		c.String(),
		strconv.FormatInt(in.Amount, 10),
		string(in.Cause),
		in.CauseID.String(),
	)
}

// check refuses an amount that isn't positive, and a cause its direction doesn't take: gold is made only by a drop, a quest, a boss's box or a shop, and destroyed only by a shop, a reset or the fee, so a credit for a reset or a debit for a drop is refused here and by the database.
func (in GoldInput) check(credit bool) error {
	causes := model.GoldDebits
	if credit {
		causes = model.GoldCredits
	}
	switch {
	case in.Amount < 1:
		return kernel.ErrBadAmount
	case !causes[in.Cause]:
		return kernel.ErrBadGoldCause
	}
	return nil
}

// goldable is the refusal of a gold line of a batch, nil when it may be credited.
func goldable(in AddInput) error {
	return GoldInput{Amount: in.Gold, Cause: goldCause(in)}.check(true)
}

// goldCause is the cause of a gold line: a drop's unless it names another.
func goldCause(in AddInput) model.GoldCause {
	if in.GoldCause == "" {
		return model.GoldDrop
	}
	return in.GoldCause
}

// ledger is the gold: credits and debits in a transaction, once per key, each logged in the wallet's history.
type ledger struct {
	store ledgerStore
}

// ledgerStore is what the ledger asks of persistence outside a unit of work.
type ledgerStore interface {
	InTx(ctx context.Context, fn func(uow UnitOfWork) error) error
	Charged(
		ctx context.Context,
		character kernel.CharacterID,
		cause model.GoldCause,
		id uuid.UUID,
	) (model.Wallet, bool, error)
}

// Debit takes gold from the wallet, once per key; model.ErrNotEnoughGold when it holds less, which stores no reply.
func (s *ledger) Debit(ctx context.Context, actor model.Actor, in GoldInput) (Changes, error) {
	if err := in.check(false); err != nil {
		return Changes{}, err
	}
	var res Changes
	err := s.store.InTx(ctx, func(uow UnitOfWork) error {
		var err error
		res, err = uow.Idempotency().
			Run(ctx, actor.Account, scopeDebit, in.Key, in.fingerprint(actor.Character, "debit"), func() (Changes, error) {
				return s.debit(ctx, uow, actor.Character, in)
			})
		return err
	})
	return res, err
}

// Charged is what cause id changed in the character's wallet, so a charge whose answer the caller missed is found by its key.
func (s *ledger) Charged(
	ctx context.Context,
	character kernel.CharacterID,
	cause model.GoldCause,
	id uuid.UUID,
) (model.Wallet, bool, error) {
	if !model.GoldDebits[cause] && !model.GoldCredits[cause] {
		return model.Wallet{}, false, kernel.ErrBadGoldCause
	}
	return s.store.Charged(ctx, character, cause, id)
}

func (s *ledger) credit(ctx context.Context, uow UnitOfWork, owner kernel.CharacterID, in GoldInput) (Changes, error) {
	if err := in.check(true); err != nil {
		return Changes{}, err
	}
	balance, err := uow.Wallets().Credit(ctx, owner, in.Amount)
	if err != nil {
		return Changes{}, err
	}
	return s.logged(ctx, uow, owner, in, in.Amount, balance)
}

func (s *ledger) debit(ctx context.Context, uow UnitOfWork, owner kernel.CharacterID, in GoldInput) (Changes, error) {
	if err := in.check(false); err != nil {
		return Changes{}, err
	}
	balance, err := uow.Wallets().Debit(ctx, owner, in.Amount)
	if err != nil {
		return Changes{}, err
	}
	return s.logged(ctx, uow, owner, in, -in.Amount, balance)
}

// logged appends the change to the wallet's history and answers with it.
func (s *ledger) logged(
	ctx context.Context,
	uow UnitOfWork,
	owner kernel.CharacterID,
	in GoldInput,
	delta, balance int64,
) (Changes, error) {
	e := model.WalletEvent{
		Character:    owner,
		Delta:        delta,
		BalanceAfter: balance,
		Cause:        in.Cause,
		CauseID:      in.CauseID,
		OccurredAt:   time.Now(),
	}
	revision, err := uow.Wallets().Append(ctx, e)
	if err != nil {
		return Changes{}, err
	}
	return Changes{Wallet: &model.Wallet{Balance: balance, Delta: delta, Revision: revision}}, nil
}

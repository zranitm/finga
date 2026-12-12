// Package item is the item module's Postgres store behind application.Store.
package item

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	application "finga/internal/application/item"
	model "finga/internal/model/item"
	"finga/internal/repository/item/internal/db"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
	"finga/pkg/dbx"
	"finga/pkg/idempotency"
	"finga/pkg/idempotency/idempotencypg"
	"finga/pkg/outbox/outboxpg"
)

// Postgres is the module's store; every error it returns is classified into the model's.
type Postgres struct {
	pool *pgxpool.Pool
	q    *db.Queries
	obs  dbx.Observer // hears each transaction; nil hears none
}

// NewPostgres builds the store over a pool, telling obs about each transaction.
func NewPostgres(pool *pgxpool.Pool, obs dbx.Observer) *Postgres {
	return &Postgres{pool: pool, q: db.New(pool), obs: obs}
}

// InTx runs fn in one transaction; fn may be retried, so it must have no outside side effects.
func (p *Postgres) InTx(ctx context.Context, fn func(uow application.UnitOfWork) error) error {
	err := dbx.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		return fn(p.unitOfWork(tx))
	}, dbx.Observed(p.obs))
	return failures.Classify(err)
}

// Sales is the sales repository bound to the pool, stamped at this call.
func (p *Postgres) Sales() application.SaleClearer { return sales{q: p.q, now: dbx.Now()} }

func (p *Postgres) unitOfWork(tx pgx.Tx) application.UnitOfWork {
	q, now := db.New(tx), dbx.Now()
	return unitOfWork{
		tx:      tx,
		items:   repo{q: q, now: now},
		events:  eventRepo{q: q, now: now},
		notices: notices{w: outboxpg.NewWriter(tx, now)},
		idem:    idem{tx: tx, store: idempotencypg.NewStore(tx, now)},
		handIns: handIns{q: q, now: now},
		closet:  closet{q: q, now: now},
		wallets: wallets{q: q, now: now},
		sales:   sales{q: q, now: now},
		market:  market{q: q, now: now},
		tries:   tries{q: q, now: now},
	}
}

// PruneKeys deletes at most limit idempotency keys made before the time.
func (p *Postgres) PruneKeys(ctx context.Context, before time.Time, limit int) (int64, error) {
	return idempotencypg.Prune(ctx, p.pool, before, limit)
}

// PrunePublished deletes at most limit outbox events published before the time.
func (p *Postgres) PrunePublished(ctx context.Context, before time.Time, limit int) (int64, error) {
	return outboxpg.PrunePublished(ctx, p.pool, before, limit)
}

// PruneUnpublished deletes at most limit outbox events made before the time that no relay sent.
func (p *Postgres) PruneUnpublished(ctx context.Context, before time.Time, limit int) (int64, error) {
	return outboxpg.PruneUnpublished(ctx, p.pool, before, limit)
}

// Unpublished is how many outbox events wait for a relay.
func (p *Postgres) Unpublished(ctx context.Context) (int64, error) {
	return outboxpg.Unpublished(ctx, p.pool)
}

// Inventory lists the owner's inventory, by tab and slot, read with its revision from one snapshot.
func (p *Postgres) Inventory(ctx context.Context, owner kernel.CharacterID) (model.Inventory, error) {
	var inv model.Inventory
	err := dbx.InTx(ctx, p.pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		revision, err := q.InventoryRevision(ctx, uuid.UUID(owner))
		if err != nil {
			return err
		}
		rows, err := q.ListInventory(ctx, uuid.UUID(owner))
		if err != nil {
			return err
		}
		items, err := withRolls(ctx, q, rows)
		if err != nil {
			return err
		}
		gold, err := q.WalletBalance(ctx, uuid.UUID(owner))
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		goldRevision, err := q.WalletRevision(ctx, uuid.UUID(owner))
		if err != nil {
			return err
		}
		inv = model.Inventory{
			Revision:     uint64(revision),
			Items:        items,
			Gold:         gold,
			GoldRevision: goldRevision,
		} //nolint:gosec // a revision is never negative
		return nil
	}, dbx.Observed(p.obs), dbx.Snapshot())
	if err != nil {
		return model.Inventory{}, failures.Classify(err)
	}
	return inv, nil
}

// HandedIn lists the owner's hand-ins of the completions asked.
func (p *Postgres) HandedIn(
	ctx context.Context,
	owner kernel.CharacterID,
	asked []application.QuestCompletion,
) ([]application.HandIn, error) {
	params := db.ListHandInsParams{CharacterID: uuid.UUID(owner)}
	for _, c := range asked {
		params.QuestIds = append(params.QuestIds, c.Quest)
		params.Completions = append(params.Completions, int32(c.Completion)) //nolint:gosec // completions are small
	}
	rows, err := p.q.ListHandIns(ctx, params)
	if err != nil {
		return nil, failures.Classify(err)
	}
	out := make([]application.HandIn, 0, len(rows))
	for _, r := range rows {
		h, err := handInOf(r.QuestID, r.Completion, r.ID, r.RequestHash, r.Result)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, nil
}

// Charged is what a cause moved in the character's wallet.
func (p *Postgres) Charged(
	ctx context.Context,
	character kernel.CharacterID,
	cause model.GoldCause,
	id uuid.UUID,
) (model.Wallet, bool, error) {
	row, err := p.q.WalletEventByCause(
		ctx,
		db.WalletEventByCauseParams{CharacterID: uuid.UUID(character), CauseType: string(cause), CauseID: &id},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Wallet{}, false, nil
	}
	if err != nil {
		return model.Wallet{}, false, failures.Classify(err)
	}
	return model.Wallet{Balance: row.BalanceAfter, Delta: row.Delta, Revision: row.ID}, true, nil
}

// unitOfWork stamps every row it writes with now, the transaction's time on the app's clock.
type unitOfWork struct {
	tx      pgx.Tx
	items   repo
	events  eventRepo
	notices notices
	idem    idem
	handIns handIns
	closet  closet
	wallets wallets
	sales   sales
	market  market
	tries   tries
}

// Items is the item repository bound to the transaction.
func (u unitOfWork) Items() application.Repository { return u.items }

// Events is the event repository bound to the transaction.
func (u unitOfWork) Events() application.EventRepository { return u.events }

// Notices sends notices in the transaction.
func (u unitOfWork) Notices() application.Notices { return u.notices }

// Idempotency is the idempotency store bound to the transaction.
func (u unitOfWork) Idempotency() application.Idempotency { return u.idem }

// HandIns is the hand-in record bound to the transaction.
func (u unitOfWork) HandIns() application.HandIns { return u.handIns }

// Wardrobe is the wardrobe bound to the transaction.
func (u unitOfWork) Wardrobe() application.Wardrobe { return u.closet }

// Wallets is the wallet store bound to the transaction.
func (u unitOfWork) Wallets() application.Wallets { return u.wallets }

// Sales is the shop sales bound to the transaction.
func (u unitOfWork) Sales() application.Sales { return u.sales }

// Market is the marketplace bound to the transaction.
func (u unitOfWork) Market() application.Market { return u.market }

// Tries is the forge's record of tries bound to the transaction.
func (u unitOfWork) Tries() application.Tries { return u.tries }

// Savepoint runs fn under a savepoint, rolled back to when fn fails; only one is open at a time.
func (u unitOfWork) Savepoint(ctx context.Context, fn func() error) error {
	if _, err := u.tx.Exec(ctx, `SAVEPOINT one`); err != nil {
		return err
	}
	if err := fn(); err != nil {
		for _, undo := range []string{`ROLLBACK TO SAVEPOINT one`, `RELEASE SAVEPOINT one`} {
			if _, undoErr := u.tx.Exec(ctx, undo); undoErr != nil {
				return errors.Join(err, undoErr)
			}
		}
		return err
	}
	_, err := u.tx.Exec(ctx, `RELEASE SAVEPOINT one`)
	return err
}

type repo struct {
	q   *db.Queries
	now dbx.Stamp
}

// RecordStarterGrant inserts the owner's grant unless it has one.
func (r repo) RecordStarterGrant(ctx context.Context, owner kernel.CharacterID) (bool, error) {
	n, err := r.q.RecordStarterGrant(ctx, db.RecordStarterGrantParams{CharacterID: uuid.UUID(owner), Now: r.now})
	return n == 1, err
}

// LockInventory takes the owner's lock, then locks the owner's inventory rows in ID order.
func (r repo) LockInventory(ctx context.Context, owner kernel.CharacterID) ([]model.Item, error) {
	if err := r.q.LockOwner(ctx, owner.String()); err != nil {
		return nil, err
	}
	rows, err := r.q.LockInventory(ctx, uuid.UUID(owner))
	if err != nil {
		return nil, err
	}
	items, err := withRolls(ctx, r.q, rows)
	if err != nil {
		return nil, err
	}
	model.SortInventory(items)
	return items, nil
}

// LockOwned locks one item that belongs to owner; no row otherwise.
func (r repo) LockOwned(ctx context.Context, id kernel.ItemID, owner kernel.CharacterID) (model.Item, error) {
	row, err := r.q.LockOwnedItem(ctx, db.LockOwnedItemParams{ID: uuid.UUID(id), OwnerID: uuid.UUID(owner)})
	if err != nil {
		return model.Item{}, err
	}
	switch row.Location {
	case "equipped":
		return model.Item{}, kernel.ErrItemWorn
	case "inventory":
	default:
		return model.Item{}, pgx.ErrNoRows
	}
	items, err := withRolls(ctx, r.q, []db.Item{row})
	if err != nil {
		return model.Item{}, err
	}
	return items[0], nil
}

// Insert adds an inventory row, and equipment's roll beside it.
func (r repo) Insert(ctx context.Context, it model.Item) error {
	p := db.InsertItemParams{
		ID: uuid.UUID(it.ID), TemplateID: it.TemplateID, OwnerID: uuid.UUID(it.Owner), Location: "inventory",
		Quantity: int32(it.Quantity), //nolint:gosec // quantities are small
		Now:      r.now,
	}
	if it.Worn() {
		p.Location, p.EquipSlot = "equipped", &it.EquipSlot
	} else {
		tab, slot := string(it.Tab), int32(it.Slot) //nolint:gosec // slots are small
		p.Tab, p.Slot = &tab, &slot
	}
	err := r.q.InsertItem(ctx, p)
	if err != nil || it.Stats == nil {
		return err
	}
	return r.AddRoll(ctx, it.ID, *it.Stats)
}

// AddRoll inserts an item's roll.
func (r repo) AddRoll(ctx context.Context, id kernel.ItemID, s progression.ItemStats) error {
	//nolint:gosec // stats are small
	return r.q.InsertRoll(ctx, db.InsertRollParams{
		ItemID: uuid.UUID(id),
		Str:    int32(s.STR),
		Dex:    int32(s.DEX),
		Int:    int32(s.INT),
		Agi:    int32(s.AGI),
		Vit:    int32(s.VIT),
		PhysicalAttack: int32(
			s.PhysicalAttack,
		),
		MagicAttack:     int32(s.MagicAttack),
		PhysicalDefense: int32(s.PhysicalDefense),
		MagicDefense:    int32(s.MagicDefense),
		MaxHp:           int32(s.MaxHP),
		Accuracy:        int32(s.Accuracy),
		Evasion:         int32(s.Evasion),
		CritRate: int32(
			s.CritRate,
		),
		CritDamage:    int32(s.CritDamage),
		Penetration:   int32(s.Penetration),
		HpRegen:       int32(s.HPRegen),
		CooldownSpeed: int32(s.CooldownSpeed),
		MoveSpeed:     int32(s.MoveSpeed),
		Now:           r.now,
	})
}

// SetQuantity changes a quantity.
func (r repo) SetQuantity(ctx context.Context, id kernel.ItemID, quantity int) error {
	n, err := r.q.SetQuantity(
		ctx,
		db.SetQuantityParams{ID: uuid.UUID(id), Quantity: int32(quantity), Now: r.now},
	) //nolint:gosec // quantities are small
	return dbx.RowsOrNotFound(n, err)
}

// SetSlot moves an item to a slot.
func (r repo) SetSlot(ctx context.Context, id kernel.ItemID, tab gamedata.Tab, slot int) error {
	t, s := string(tab), int32(slot) //nolint:gosec // slots are small
	n, err := r.q.SetSlot(ctx, db.SetSlotParams{ID: uuid.UUID(id), Tab: &t, Slot: &s, Now: r.now})
	return dbx.RowsOrNotFound(n, err)
}

// Restore puts a destroyed item back in an inventory slot, with its quantity.
func (r repo) Restore(ctx context.Context, id kernel.ItemID, tab gamedata.Tab, slot, quantity int) error {
	t, s := string(
		tab,
	), int32(
		slot,
	) //nolint:gosec // slots are small
	n, err := r.q.RestoreItem(
		ctx,
		db.RestoreItemParams{ID: uuid.UUID(id), Tab: &t, Slot: &s, Quantity: int32(quantity), Now: r.now},
	) //nolint:gosec // quantities are small
	return dbx.RowsOrNotFound(n, err)
}

// SetEquipped wears an item in an equip slot.
func (r repo) SetEquipped(ctx context.Context, id kernel.ItemID, equipSlot string) error {
	n, err := r.q.SetEquipped(ctx, db.SetEquippedParams{ID: uuid.UUID(id), EquipSlot: &equipSlot, Now: r.now})
	return dbx.RowsOrNotFound(n, err)
}

// SetEnhancement sets a weapon's level.
func (r repo) SetEnhancement(ctx context.Context, id kernel.ItemID, level int) error {
	n, err := r.q.SetEnhancement(
		ctx,
		db.SetEnhancementParams{ID: uuid.UUID(id), Enhancement: int16(level), Now: r.now},
	) //nolint:gosec // a level is 0 to 15
	return dbx.RowsOrNotFound(n, err)
}

// NextRevision counts one more change to the owner's inventory.
func (r repo) NextRevision(ctx context.Context, owner kernel.CharacterID) (uint64, error) {
	revision, err := r.q.NextRevision(ctx, db.NextRevisionParams{OwnerID: uuid.UUID(owner), Now: r.now})
	return uint64(revision), err //nolint:gosec // a revision is never negative
}

// Destroy marks an item destroyed with quantity 0 rather than deleting the row.
func (r repo) Destroy(ctx context.Context, id kernel.ItemID) error {
	n, err := r.q.DestroyItem(ctx, db.DestroyItemParams{ID: uuid.UUID(id), Now: r.now})
	return dbx.RowsOrNotFound(n, err)
}

type eventRepo struct {
	q   *db.Queries
	now dbx.Stamp
}

// Append adds one line to the item history.
func (r eventRepo) Append(ctx context.Context, e model.Event) error {
	params := db.InsertItemEventParams{
		ItemID: uuid.UUID(
			e.ItemID,
		),
		Kind:          string(e.Kind),
		QuantityDelta: int32(e.QuantityDelta), //nolint:gosec // quantities are small
		CauseType:     string(e.Cause.Type),
		OccurredAt:    e.OccurredAt,
		Now:           r.now,
	}
	if e.FromOwner != nil {
		u := uuid.UUID(*e.FromOwner)
		params.FromOwner = &u
	}
	if e.ToOwner != nil {
		u := uuid.UUID(*e.ToOwner)
		params.ToOwner = &u
	}
	if e.Cause.ID != uuid.Nil {
		u := e.Cause.ID
		params.CauseID = &u
	}
	if e.Cause.Quest != "" {
		params.QuestID = &e.Cause.Quest
	}
	return r.q.InsertItemEvent(ctx, params)
}

type handIns struct {
	q   *db.Queries
	now dbx.Stamp
}

// Claim takes the owner's inventory lock, then reads the completion's record.
func (h handIns) Claim(
	ctx context.Context,
	owner kernel.CharacterID,
	c application.QuestCompletion,
) (application.HandIn, bool, error) {
	if err := h.q.LockOwner(ctx, owner.String()); err != nil {
		return application.HandIn{}, false, err
	}
	completion := int32(c.Completion) //nolint:gosec // completions are small
	row, err := h.q.FindHandIn(
		ctx,
		db.FindHandInParams{CharacterID: uuid.UUID(owner), QuestID: c.Quest, Completion: completion},
	)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return application.HandIn{}, false, nil
	case err != nil:
		return application.HandIn{}, false, err
	}
	stored, err := handInOf(c.Quest, completion, row.ID, row.RequestHash, row.Result)
	return stored, err == nil, err
}

// Record keeps a hand-in, its Result stored as a reply.
func (h handIns) Record(ctx context.Context, owner kernel.CharacterID, in application.HandIn) error {
	result, err := encodeReply(in.Result)
	if err != nil {
		return err
	}
	return h.q.InsertHandIn(ctx, db.InsertHandInParams{
		CharacterID: uuid.UUID(
			owner,
		),
		QuestID:     in.Quest,
		Completion:  int32(in.Completion), //nolint:gosec // completions are small
		ID:          in.ID,
		RequestHash: in.Fingerprint,
		Result:      result,
		Now:         h.now,
	})
}

func handInOf(quest string, completion int32, id uuid.UUID, fingerprint, result []byte) (application.HandIn, error) {
	res, err := decodeReply(result)
	if err != nil {
		return application.HandIn{}, err
	}
	return application.HandIn{
		Quest:       quest,
		Completion:  int(completion),
		ID:          id,
		Fingerprint: fingerprint,
		Result:      res,
	}, nil
}

// idem adapts pkg/idempotency, storing the Result as a reply.
type idem struct {
	tx    pgx.Tx
	store idempotency.Store
}

// Lock takes key's lock for the account until the transaction ends.
func (i idem) Lock(ctx context.Context, owner kernel.AccountID, scope, key string) error {
	return idempotencypg.Lock(ctx, i.tx, owner.String(), scope, key)
}

// Run runs fn once per key for the account.
func (i idem) Run(
	ctx context.Context,
	owner kernel.AccountID,
	scope, key string,
	fingerprint []byte,
	fn func() (application.Changes, error),
) (application.Changes, error) {
	raw, err := i.store.Do(ctx, owner.String(), scope, key, fingerprint, func() ([]byte, error) {
		res, err := fn()
		if err != nil {
			return nil, err
		}
		return encodeReply(res)
	})
	if err != nil {
		if errors.Is(err, idempotency.ErrKeyReused) {
			return application.Changes{}, fmt.Errorf("%w: %w", kernel.ErrIdempotencyKeyReused, err)
		}
		return application.Changes{}, err
	}
	return decodeReply(raw)
}

// withRolls is the items read, each with its roll if it has one.
func withRolls(ctx context.Context, q *db.Queries, rows []db.Item) ([]model.Item, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	rolls, err := q.ListRolls(ctx, ids)
	if err != nil {
		return nil, err
	}
	byItem := make(map[uuid.UUID]*progression.ItemStats, len(rolls))
	for _, r := range rolls {
		byItem[r.ItemID] = statsOf(r)
	}
	out := make([]model.Item, 0, len(rows))
	for _, r := range rows {
		it := toItem(r)
		it.Stats = byItem[r.ID]
		out = append(out, it)
	}
	return out, nil
}

func toItem(r db.Item) model.Item {
	it := model.Item{
		ID:          kernel.ItemID(r.ID),
		TemplateID:  r.TemplateID,
		Owner:       kernel.CharacterID(r.OwnerID),
		Quantity:    int(r.Quantity),
		Enhancement: int(r.Enhancement),
	}
	if r.Tab != nil {
		it.Tab = gamedata.Tab(*r.Tab)
	}
	if r.Slot != nil {
		it.Slot = int(*r.Slot)
	}
	if r.EquipSlot != nil {
		it.EquipSlot = *r.EquipSlot
	}
	return it
}

const (
	constraintSlot      = "one_item_per_slot"
	constraintEquipSlot = "one_item_per_equip_slot"
	constraintQuantity  = "items_quantity_check"
)

// failures maps a missing row and constraint errors to the model's, as dbx makes timeouts and outages transient.ErrUnavailable; each keeps its cause, so InTx's retries still see 40001.
var failures = dbx.Errors{
	NotFound: kernel.ErrItemNotFound,
	Constraints: map[string]error{
		constraintSlot:      kernel.ErrSlotTaken,
		constraintEquipSlot: kernel.ErrSlotTaken,
		constraintQuantity:  kernel.ErrBadQuantity,
	},
}

// statsOf is a roll row as the stats it holds.
func statsOf(r db.ItemRoll) *progression.ItemStats {
	return &progression.ItemStats{
		STR: int(r.Str),
		DEX: int(r.Dex),
		INT: int(r.Int),
		AGI: int(r.Agi),
		VIT: int(r.Vit),
		PhysicalAttack: int(
			r.PhysicalAttack,
		),
		MagicAttack:     int(r.MagicAttack),
		PhysicalDefense: int(r.PhysicalDefense),
		MagicDefense:    int(r.MagicDefense),
		MaxHP:           int(r.MaxHp),
		Accuracy:        int(r.Accuracy),
		Evasion:         int(r.Evasion),
		CritRate: int(
			r.CritRate,
		),
		CritDamage:    int(r.CritDamage),
		Penetration:   int(r.Penetration),
		HPRegen:       int(r.HpRegen),
		CooldownSpeed: int(r.CooldownSpeed),
		MoveSpeed:     int(r.MoveSpeed),
	}
}

// rollOf reads a roll joined as Postgres's to_jsonb gives it, by column name; nil when the item has none.
func rollOf(raw []byte) (*progression.ItemStats, error) {
	if raw == nil {
		return nil, nil
	}
	var r progression.ItemStats
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("item roll: %w", err)
	}
	return &r, nil
}

// RollOf is an item's roll, nil when it has none.
func (r repo) RollOf(ctx context.Context, id kernel.ItemID) (*progression.ItemStats, error) {
	rolls, err := r.q.ListRolls(ctx, []uuid.UUID{uuid.UUID(id)})
	if err != nil || len(rolls) == 0 {
		return nil, err
	}
	return statsOf(rolls[0]), nil
}

// OpenSales lists the owner's open sales, newest first, each with the roll of the item sold.
func (p *Postgres) OpenSales(ctx context.Context, owner kernel.CharacterID, keep int) ([]model.ShopSale, error) {
	rows, err := p.q.ListOpenShopSales(
		ctx,
		db.ListOpenShopSalesParams{CharacterID: uuid.UUID(owner), Max: int32(keep)},
	) //nolint:gosec // the buy-back's length is small
	if err != nil {
		return nil, failures.Classify(err)
	}
	out := make([]model.ShopSale, 0, len(rows))
	for _, r := range rows {
		s := saleOf(r.ShopSale)
		if s.Stats, err = rollOf(r.Roll); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

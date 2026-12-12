package item

import (
	"context"
	"time"

	model "finga/internal/model/item"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
)

// stock is what every aggregate that gives, takes or places items reaches into: the inventory read and locked, an add that stacks and places, and a take across stacks.
type stock struct {
	store stockStore
}

// stockStore is what stock reads outside a transaction.
type stockStore interface {
	Inventory(ctx context.Context, owner kernel.CharacterID) (model.Inventory, error)
}

// Inventory lists the character's items, at the revision they show.
func (s *stock) Inventory(ctx context.Context, owner kernel.CharacterID) (model.Inventory, error) {
	return s.store.Inventory(ctx, owner)
}

// lockInventory locks the owner's inventory.
func (s *stock) lockInventory(ctx context.Context, uow UnitOfWork, owner kernel.CharacterID) ([]model.Item, error) {
	return uow.Items().LockInventory(ctx, owner)
}

// add puts quantity of tmpl in the inventory; stats is equipment's roll, nil for anything else.
func (s *stock) add(
	ctx context.Context,
	uow UnitOfWork,
	owner kernel.CharacterID,
	tmpl gamedata.Item,
	quantity int,
	stats *progression.ItemStats,
	cause model.Cause,
) (Changes, error) {
	inv, err := s.lockInventory(ctx, uow, owner)
	if err != nil {
		return Changes{}, err
	}
	now := time.Now()
	notice := model.NoticeGranted
	if cause.Type == model.CauseDrop {
		notice = model.NoticeLooted
	}
	record := func(it *model.Item, kind model.EventKind, delta int) error {
		if err := uow.Events().
			Append(ctx, model.Event{ItemID: it.ID, Kind: kind, QuantityDelta: delta, ToOwner: &owner, Cause: cause, OccurredAt: now}); err != nil {
			return err
		}
		return uow.Notices().
			Send(ctx, model.Notice{Kind: notice, Item: *it, Quantity: delta, Cause: cause, OccurredAt: now})
	}
	var res Changes
	steps, left := model.StackInto(inv, tmpl.ID, tmpl.MaxStack, quantity)
	for _, st := range steps {
		it := &inv[st.At]
		it.Quantity += st.Take
		if err := uow.Items().SetQuantity(ctx, it.ID, it.Quantity); err != nil {
			return Changes{}, err
		}
		if err := record(it, model.EventStacked, st.Take); err != nil {
			return Changes{}, err
		}
		res.Changed = append(res.Changed, model.SlotOf(*it))
	}
	if left > 0 {
		slot, ok := model.FreeSlot(inv, tmpl.Tab)
		if !ok {
			return Changes{}, model.TabFull(tmpl.Tab)
		}
		it := model.Item{
			ID:         kernel.NewItemID(),
			TemplateID: tmpl.ID,
			Owner:      owner,
			Tab:        tmpl.Tab,
			Slot:       slot,
			Quantity:   left,
			Stats:      stats,
		}
		if err := uow.Items().Insert(ctx, it); err != nil {
			return Changes{}, err
		}
		if err := record(&it, model.EventCreated, left); err != nil {
			return Changes{}, err
		}
		res.Changed = append(res.Changed, model.SlotOf(it))
	}
	return res, nil
}

// takeStacks takes quantity of a template from the stacks of inv that aren't worn, smallest first, each an event of kind with its notice and the cause, and gives the slots it changed; ErrNotEnoughItems when they hold less. It updates inv's items as it goes, so a second take from the same stacks sees what the first left.
func (s *stock) takeStacks(
	ctx context.Context,
	uow UnitOfWork,
	owner kernel.CharacterID,
	inv []model.Item,
	template string,
	quantity int,
	kind model.EventKind,
	notice model.NoticeKind,
	cause model.Cause,
	now time.Time,
) ([]model.Slot, error) {
	steps, err := model.TakeFrom(inv, template, quantity)
	if err != nil {
		return nil, err
	}
	var changed []model.Slot
	for _, st := range steps {
		it := &inv[st.At]
		err := uow.Events().Append(ctx, model.Event{
			ItemID:        it.ID,
			Kind:          kind,
			QuantityDelta: -st.Take,
			FromOwner:     &owner,
			Cause:         cause,
			OccurredAt:    now,
		})
		if err != nil {
			return nil, err
		}
		if err := uow.Notices().
			Send(ctx, model.Notice{Kind: notice, Item: *it, Quantity: -st.Take, Cause: cause, OccurredAt: now}); err != nil {
			return nil, err
		}
		it.Quantity -= st.Take
		if it.Quantity == 0 {
			if err := uow.Items().Destroy(ctx, it.ID); err != nil {
				return nil, err
			}
			changed = merged(changed, model.Slot{Tab: it.Tab, Slot: it.Slot})
		} else {
			if err := uow.Items().SetQuantity(ctx, it.ID, it.Quantity); err != nil {
				return nil, err
			}
			changed = merged(changed, model.SlotOf(*it))
		}
	}
	return changed, nil
}

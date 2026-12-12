package item

import (
	"context"
	"strconv"
	"time"

	model "finga/internal/model/item"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/pkg/idempotency"
)

const scopeEnhance = "item.enhance"

// EnhanceInput tries once to raise a weapon a level; At is the level the weapon was at when the window showed the try, so a double click never tries twice.
type EnhanceInput struct {
	Key    string
	ItemID kernel.ItemID
	At     int
}

func (in EnhanceInput) fingerprint(c kernel.CharacterID) []byte {
	return idempotency.Fingerprint("item.enhance/1", c.String(), in.ItemID.String(), strconv.Itoa(in.At))
}

// Enhance takes a try's gold and materials, rolls its result, applies it and keeps the try with its chances and rolls, in one transaction. A weapon not at the level asked, not the character's or not a weapon, a weapon at +15, or too little gold or materials changes nothing; a retried key replays the answer without rolling again.
func (s *cases) Enhance(ctx context.Context, actor model.Actor, in EnhanceInput) (Changes, error) {
	in.Key = keyID(in.Key).String() // "k-<uuid>" and "<uuid>" are one key: the try's unique index sees the UUID alone
	var res Changes
	err := s.store.InTx(ctx, func(uow UnitOfWork) error {
		var err error
		res, err = uow.Idempotency().
			Run(ctx, actor.Account, scopeEnhance, in.Key, in.fingerprint(actor.Character), func() (Changes, error) {
				res, err := s.enhance(ctx, uow, actor.Character, in)
				return revised(ctx, uow, actor.Character, res, err)
			})
		return err
	})
	return res, err
}

func (s *cases) enhance(
	ctx context.Context,
	uow UnitOfWork,
	owner kernel.CharacterID,
	in EnhanceInput,
) (Changes, error) {
	inv, err := s.lockInventory(ctx, uow, owner) // the inventory's lock, then the wallet's, as a shop buy takes them
	if err != nil {
		return Changes{}, err
	}
	at := model.Find(inv, func(it model.Item) bool { return it.ID == in.ItemID })
	if at == nil || at.Quantity == 0 {
		return Changes{}, kernel.ErrItemNotFound // someone else's, listed or gone
	}
	weapon := *at
	tmpl, ok := s.content.Item(weapon.TemplateID)
	if !ok {
		return Changes{}, kernel.ErrUnknownItem
	}
	if tmpl.Tab != gamedata.Equip || tmpl.Slot != gamedata.Weapon {
		return Changes{}, kernel.ErrNotAWeapon
	}
	switch {
	case weapon.Enhancement != in.At:
		return Changes{}, kernel.ErrEnhanceStale
	case weapon.Enhancement >= gamedata.MaxEnhancement:
		return Changes{}, kernel.ErrMaxEnhanced
	}
	rules := s.content.Enhance()
	try, ok := rules.TryFor(tmpl.MinLevel, weapon.Enhancement)
	if !ok {
		return Changes{}, kernel.ErrNotAWeapon // no whetstone grade takes its level; the loader guarantees every weapon one
	}
	key, now := keyID(in.Key), time.Now()
	cause := model.Cause{Type: model.CauseEnhance, ID: key}
	paid, err := s.debit(ctx, uow, owner, GoldInput{Amount: try.Gold, Cause: model.GoldEnhance, CauseID: key})
	if err != nil {
		return Changes{}, err
	}
	var res Changes
	res.Wallet = paid.Wallet
	taken, err := s.takeStacks(
		ctx,
		uow,
		owner,
		inv,
		try.Stone,
		try.Stones,
		model.EventUsed,
		model.NoticeUsed,
		cause,
		now,
	)
	if err != nil {
		return Changes{}, err
	}
	res.Changed = taken
	if try.Essence {
		more, err := s.takeStacks(
			ctx,
			uow,
			owner,
			inv,
			rules.Essence.Item,
			1,
			model.EventUsed,
			model.NoticeUsed,
			cause,
			now,
		)
		if err != nil {
			return Changes{}, err
		}
		res.Changed = merged(res.Changed, more...)
	}

	out := rollTry(s.dice, try, weapon.Enhancement)
	res.Enhanced = &out

	switch out.Result {
	case model.EnhanceSucceeded:
		if err := uow.Items().SetEnhancement(ctx, weapon.ID, out.To); err != nil {
			return Changes{}, err
		}
		if err := uow.Events().
			Append(ctx, model.Event{ItemID: weapon.ID, Kind: model.EventEnhanced, Cause: cause, OccurredAt: now}); err != nil {
			return Changes{}, err
		}
		weapon.Enhancement = out.To
	case model.EnhanceBroke:
		if weapon.Worn() { // it leaves the slot first, so the worn items still match their equip events
			if err := uow.Events().
				Append(ctx, model.Event{ItemID: weapon.ID, Kind: model.EventUnequipped, FromOwner: &owner, Cause: cause, OccurredAt: now}); err != nil {
				return Changes{}, err
			}
		}
		if err := uow.Events().
			Append(ctx, model.Event{ItemID: weapon.ID, Kind: model.EventBroken, QuantityDelta: -weapon.Quantity, FromOwner: &owner, Cause: cause, OccurredAt: now}); err != nil {
			return Changes{}, err
		}
		if err := uow.Items().Destroy(ctx, weapon.ID); err != nil {
			return Changes{}, err
		}
	}
	if err := uow.Notices().
		Send(ctx, model.Notice{Kind: model.NoticeEnhanced, Item: weapon, Cause: cause, OccurredAt: now}); err != nil {
		return Changes{}, err
	}
	if err := uow.Tries().
		Record(ctx, model.EnhanceTry{Key: key, Character: owner, Item: weapon.ID, Template: weapon.TemplateID, Enhanced: out, Gold: try.Gold, Stone: try.Stone, Stones: try.Stones, Essence: try.Essence, TriedAt: now}); err != nil {
		return Changes{}, err
	}
	for _, it := range inv { // what the character wears now, for the world to count their stats from
		if !it.Worn() {
			continue
		}
		switch {
		case it.ID == weapon.ID && out.Result == model.EnhanceBroke:
		case it.ID == weapon.ID:
			res.Worn = append(res.Worn, weapon)
		default:
			res.Worn = append(res.Worn, it)
		}
	}
	switch {
	case weapon.Worn() && out.Result == model.EnhanceBroke:
		res.Equipment = []model.WornSlot{{Slot: weapon.EquipSlot}}
	case weapon.Worn():
		res.Equipment = []model.WornSlot{{Slot: weapon.EquipSlot, Item: &weapon}}
	case out.Result == model.EnhanceBroke:
		res.Changed = merged(res.Changed, model.Slot{Tab: weapon.Tab, Slot: weapon.Slot})
	default:
		res.Changed = merged(res.Changed, model.SlotOf(weapon))
	}
	return res, nil
}

// rollTry rolls a try from level from: a roll of 0 to 99 below the chance succeeds, and a failure of a try that can break rolls again, broken when that is below the break chance. Each roll is one draw, so a try that can't break draws once.
func rollTry(dice Dice, try gamedata.Try, from int) model.Enhanced {
	out := model.Enhanced{From: from, To: from, Chance: try.Success, BreakChance: try.Break, Roll: dice.IntN(100)}
	switch {
	case out.Roll < try.Success:
		out.Result, out.To = model.EnhanceSucceeded, try.To
	case try.Break > 0:
		r := dice.IntN(100)
		out.BreakRoll = &r
		out.Result = model.EnhanceFailed
		if r < try.Break {
			out.Result = model.EnhanceBroke
		}
	default:
		out.Result = model.EnhanceFailed
	}
	return out
}

// RaiseEnhancement raises a weapon the character owns, worn or bagged, to level, for the admin API: it only raises, so a weapon already at or above level is left as it is, with no event; the rise is an enhanced event of the admin cause, no try. A level over the highest is ErrMaxEnhanced, an item that is no weapon ErrNotAWeapon.
func (s *cases) RaiseEnhancement(
	ctx context.Context,
	owner kernel.CharacterID,
	id kernel.ItemID,
	level int,
) (Changes, error) {
	if level > gamedata.MaxEnhancement {
		return Changes{}, kernel.ErrMaxEnhanced
	}
	var res Changes
	err := s.store.InTx(ctx, func(uow UnitOfWork) error {
		res = Changes{}
		inv, err := s.lockInventory(ctx, uow, owner)
		if err != nil {
			return err
		}
		at := model.Find(inv, func(it model.Item) bool { return it.ID == id })
		if at == nil || at.Quantity == 0 {
			return kernel.ErrItemNotFound
		}
		weapon := *at
		if tmpl, ok := s.content.Item(
			weapon.TemplateID,
		); !ok || tmpl.Tab != gamedata.Equip ||
			tmpl.Slot != gamedata.Weapon {
			return kernel.ErrNotAWeapon
		}
		if level <= weapon.Enhancement {
			return nil
		}
		now := time.Now()
		cause := model.Cause{Type: model.CauseAdmin}
		if err := uow.Items().SetEnhancement(ctx, weapon.ID, level); err != nil {
			return err
		}
		if err := uow.Events().
			Append(ctx, model.Event{ItemID: weapon.ID, Kind: model.EventEnhanced, Cause: cause, OccurredAt: now}); err != nil {
			return err
		}
		weapon.Enhancement = level
		if err := uow.Notices().
			Send(ctx, model.Notice{Kind: model.NoticeEnhanced, Item: weapon, Cause: cause, OccurredAt: now}); err != nil {
			return err
		}
		if weapon.Worn() {
			res.Equipment = []model.WornSlot{{Slot: weapon.EquipSlot, Item: &weapon}}
		} else {
			res.Changed = []model.Slot{model.SlotOf(weapon)}
		}
		res, err = revised(ctx, uow, owner, res, nil)
		return err
	})
	return res, err
}

package item

import (
	"context"
	"fmt"
	"slices"
	"time"

	"finga/internal/model/gamedata"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/pkg/idempotency"
)

func (in WardrobeRequest) fingerprint(c kernel.CharacterID) []byte {
	return idempotency.Fingerprint("item.wardrobe/1", c.String(), in.ItemID.String())
}

// The class stays out, as an equip's does: a retry after a promotion is the same request.
func (in LookRequest) fingerprint(c kernel.CharacterID) []byte {
	hide := "shown"
	if in.Look.HideHeadwear {
		hide = "hidden"
	}
	return idempotency.Fingerprint(
		"item.look/1",
		c.String(),
		in.Look.Outfit,
		in.Look.Headwear,
		in.Look.Face,
		in.Look.Weapon,
		in.Look.Wings,
		hide,
	)
}

// Wardrobe lists the account's pieces, oldest first.
func (m *Module) Wardrobe(ctx context.Context, account kernel.AccountID) ([]Piece, error) {
	found, err := m.store.Pieces(ctx, account)
	out := make([]Piece, 0, len(found))
	for _, p := range found {
		out = append(out, Piece{ID: p.ID, Cause: string(p.Cause), Item: p.Item, AddedAt: p.AddedAt})
	}
	return out, err
}

// Look is the character's look, the zero Look when it never set one.
func (m *Module) Look(ctx context.Context, character kernel.CharacterID) (model.Look, error) {
	return m.store.Look(ctx, character)
}

// AddToWardrobe takes one of an item that holds a piece and puts the piece in the account's wardrobe, in one transaction; a successful add tells the character of the slot it took from and of the piece.
func (m *Module) AddToWardrobe(ctx context.Context, actor Actor, in WardrobeRequest) (Result, error) {
	if err := checkKey(in.Key); err != nil {
		return Result{}, err
	}
	var res Changes
	err := m.store.InTx(ctx, func(uow UnitOfWork) error {
		var err error
		res, err = uow.Idempotency().
			Run(ctx, actor.Account, scopeWardrobe, in.Key, in.fingerprint(actor.Character), func() (Changes, error) {
				res, err := m.addToWardrobe(ctx, uow, actor, in.ItemID)
				return revised(ctx, uow, actor.Character, res, err)
			})
		return err
	})
	if err == nil {
		m.changed(actor, res)
		m.pushes.Broadcast(Told{To: actor.Character, Delivery: PiecesAdded{Piece: res.Piece}})
	}
	return res, err
}

func (m *Module) addToWardrobe(
	ctx context.Context,
	uow UnitOfWork,
	actor model.Actor,
	id kernel.ItemID,
) (Changes, error) {
	owner := actor.Character
	it, err := uow.Items().LockOwned(ctx, id, owner)
	if err != nil {
		return Changes{}, err // someone else's item is ErrNotFound too
	}
	piece, ok := m.content.PieceIn(it.TemplateID)
	if !ok {
		return Changes{}, kernel.ErrNotAPiece
	}
	added, err := uow.Wardrobe().Add(ctx, actor.Account, piece.ID, it.ID)
	if err != nil {
		return Changes{}, err
	}
	if !added {
		return Changes{}, kernel.ErrPieceCollected
	}
	now := time.Now()
	cause := model.Cause{Type: model.CausePlayer}
	if err := uow.Events().
		Append(ctx, model.Event{ItemID: it.ID, Kind: model.EventCollected, QuantityDelta: -1, FromOwner: &owner, Cause: cause, OccurredAt: now}); err != nil {
		return Changes{}, err
	}
	if err := uow.Notices().
		Send(ctx, model.Notice{Kind: model.NoticeCollected, Item: it, Quantity: -1, Cause: cause, OccurredAt: now}); err != nil {
		return Changes{}, err
	}
	it.Quantity--
	if it.Quantity == 0 {
		if err := uow.Items().Destroy(ctx, it.ID); err != nil {
			return Changes{}, err
		}
		return Changes{Changed: []model.Slot{{Tab: it.Tab, Slot: it.Slot}}, Piece: piece.ID}, nil
	}
	if err := uow.Items().SetQuantity(ctx, it.ID, it.Quantity); err != nil {
		return Changes{}, err
	}
	return Changes{Changed: []model.Slot{model.SlotOf(it)}, Piece: piece.ID}, nil
}

// GrantPieces puts each grant's piece in the account's wardrobe, in one transaction, giving back those new to it; a second grant of a piece changes nothing.
func (m *Module) GrantPieces(
	ctx context.Context,
	account kernel.AccountID,
	grants []PieceGrant,
) ([]PieceGrant, error) {
	in := make([]model.PieceGrant, 0, len(grants))
	for _, g := range grants {
		in = append(in, model.PieceGrant{Piece: g.Piece, Cause: model.PieceCause(g.Cause), Ref: g.Ref})
	}
	added, err := m.grantPieces(ctx, account, in)
	out := make([]PieceGrant, 0, len(added))
	for _, g := range added {
		out = append(out, PieceGrant{Piece: g.Piece, Cause: string(g.Cause), Ref: g.Ref})
	}
	return out, err
}

// grantPieces is GrantPieces on the model's grants: each grant must name a source its piece has.
func (m *Module) grantPieces(
	ctx context.Context,
	account kernel.AccountID,
	grants []model.PieceGrant,
) ([]model.PieceGrant, error) {
	for _, g := range grants {
		if !m.grantable(g) {
			return nil, fmt.Errorf("item: piece %q has no %s source %q", g.Piece, g.Cause, g.Ref)
		}
	}
	var added []model.PieceGrant
	err := m.store.InTx(ctx, func(uow UnitOfWork) error {
		added = nil // a retried transaction starts again
		for _, g := range grants {
			ok, err := uow.Wardrobe().Grant(ctx, account, g)
			if err != nil {
				return err
			}
			if ok {
				added = append(added, g)
			}
		}
		return nil
	})
	return added, err
}

// adminUnlock is the ref an admin's unlock names, as a rank or a quest names its own.
const adminUnlock = "unlock"

// UnlockPieces puts each piece in the account's wardrobe, in one transaction, for the admin's unlock: any piece in the catalogue, none by its sources. It gives back those the wardrobe lacked; the rest stay as they were.
func (m *Module) UnlockPieces(ctx context.Context, account kernel.AccountID, pieces []string) ([]string, error) {
	for _, id := range pieces {
		if _, ok := m.content.Piece(id); !ok {
			return nil, kernel.ErrUnknownPiece
		}
	}
	var added []string
	err := m.store.InTx(ctx, func(uow UnitOfWork) error {
		added = nil // a retried transaction starts again
		for _, id := range pieces {
			ok, err := uow.Wardrobe().
				Grant(ctx, account, model.PieceGrant{Piece: id, Cause: model.PieceFromAdmin, Ref: adminUnlock})
			if err != nil {
				return err
			}
			if ok {
				added = append(added, id)
			}
		}
		return nil
	})
	return added, err
}

// grantable is whether g names a source its piece has: the rank, the quest or the feat that gives it.
func (m *Module) grantable(g model.PieceGrant) bool {
	p, ok := m.content.Piece(g.Piece)
	return ok && g.Ref != "" && slices.ContainsFunc(p.From, func(src gamedata.PieceSource) bool {
		switch g.Cause {
		case model.PieceFromRank:
			return src.Rank == g.Ref
		case model.PieceFromQuest:
			return src.Quest == g.Ref
		case model.PieceFromFeat:
			return src.Feat == g.Ref
		}
		return false
	})
}

// SetLook wears in's picks: each a piece of its slot the account has collected, a weapon look of the class's kind, or "" for the class's own.
func (m *Module) SetLook(ctx context.Context, actor Actor, in LookRequest) (Result, error) {
	if err := checkKey(in.Key); err != nil {
		return Result{}, err
	}
	picks, err := m.picks(in.Look, in.Class)
	if err != nil {
		return Changes{}, err
	}
	var res Changes
	err = m.store.InTx(ctx, func(uow UnitOfWork) error {
		var err error
		res, err = uow.Idempotency().
			Run(ctx, actor.Account, scopeLook, in.Key, in.fingerprint(actor.Character), func() (Changes, error) {
				have, err := uow.Wardrobe().Collected(ctx, actor.Account, picks)
				if err != nil {
					return Changes{}, err
				}
				if len(have) != len(picks) {
					return Changes{}, kernel.ErrPieceNotCollected
				}
				look, err := uow.Wardrobe().SetLook(ctx, actor.Character, in.Look)
				return Changes{Look: &look}, err
			})
		return err
	})
	return res, err
}

// picks are look's pieces, each checked against the catalogue: known, of its slot, and a weapon look of class's kind.
func (m *Module) picks(look model.Look, class kernel.Class) ([]string, error) {
	c, ok := m.content.Class(class)
	if !ok {
		return nil, kernel.ErrWrongClass
	}
	var out []string
	for _, pick := range []struct {
		slot gamedata.LookSlot
		id   string
	}{{gamedata.OutfitSlot, look.Outfit}, {gamedata.HeadwearSlot, look.Headwear}, {gamedata.FaceSlot, look.Face}, {gamedata.WeaponSlot, look.Weapon}, {gamedata.WingsSlot, look.Wings}} {
		if pick.id == "" {
			continue
		}
		p, ok := m.content.Piece(pick.id)
		switch {
		case !ok:
			return nil, kernel.ErrUnknownPiece
		case p.Slot != pick.slot:
			return nil, kernel.ErrWrongLookSlot
		case p.Slot == gamedata.WeaponSlot && p.Kind != c.Weapon:
			return nil, kernel.ErrWrongWeaponKind
		}
		out = append(out, p.ID)
	}
	return out, nil
}

// fitLook clears a weapon look the class promoted to can't hold, in the gift's transaction, and returns the look as it stands.
func (m *Module) fitLook(
	ctx context.Context,
	uow UnitOfWork,
	owner kernel.CharacterID,
	promotes kernel.Class,
) (*model.Look, error) {
	c, ok := m.content.Class(promotes)
	if !ok {
		return nil, kernel.ErrWrongClass
	}
	look, err := uow.Wardrobe().LockLook(ctx, owner)
	if err != nil {
		return nil, err
	}
	if p, _ := m.content.Piece(look.Weapon); look.Weapon == "" || p.Kind == c.Weapon {
		return &look, nil
	}
	look.Weapon = ""
	look, err = uow.Wardrobe().SetLook(ctx, owner, look)
	return &look, err
}

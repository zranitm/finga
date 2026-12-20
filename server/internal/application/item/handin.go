package item

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"finga/internal/model/gamedata"
	model "finga/internal/model/item"
	"finga/internal/model/kernel"
	"finga/internal/model/progression"
	"finga/pkg/idempotency"
	"finga/pkg/uuidv7"
)

// HandInInput takes what a quest's collect objectives ask for and gives its item rewards and its pieces, for the completion-th time the quest is handed in.
type HandInInput struct {
	Quest      string
	Completion int
	Take       []model.Grant
	Give       []RewardLine
	Pieces     []string // each a piece the quest gives, granted to the account
	Gold       int64    // the quest's gold, credited to the wallet with its items
}

// RewardLine is one reward line; equipment comes one per line, with its roll.
type RewardLine struct {
	TemplateID string
	Quantity   int
	Stats      *progression.ItemStats
}

// HandIn is one completion of a quest handed in, as kept for good.
type HandIn struct {
	Quest       string
	Completion  int
	ID          uuid.UUID // the cause ID of the hand-in's events
	Fingerprint []byte    // of the lines it was handed in with
	Result      Changes
}

// MaxHandInLines is the most take and give lines one HandIn takes; MaxHandedIn, the most completions one HandedIn asks about.
const (
	MaxHandInLines = 32
	MaxHandedIn    = 32
)

// The rolls stay out: a repeat rolls again. A repeat with other lines still gets the stored reply, and the fingerprint only tells it apart in the log.
func (in HandInInput) fingerprint(c kernel.CharacterID) []byte {
	values := []string{c.String(), in.Quest, strconv.Itoa(in.Completion)}
	for _, t := range in.Take {
		values = append(values, "take", t.Item, strconv.Itoa(t.Quantity))
	}
	for _, g := range in.Give {
		values = append(values, "give", g.TemplateID, strconv.Itoa(g.Quantity))
	}
	for _, p := range in.Pieces {
		values = append(values, "piece", p)
	}
	if in.Gold != 0 {
		values = append(values, "gold", strconv.FormatInt(in.Gold, 10))
	}
	return idempotency.Fingerprint("item.hand_in/1", values...)
}

// HandIn takes the items a quest asks for and gives its rewards, once per completion.
func (m *Module) HandIn(ctx context.Context, actor Actor, r HandInRequest) (Result, error) {
	res, err := m.handInLines(ctx, actor, r.input())
	return res, err
}

// HandedIn is which of the completions asked about the character handed in, each with the reply it got.
func (m *Module) HandedIn(ctx context.Context, owner kernel.CharacterID, asked []Completion) ([]HandedIn, error) {
	found, err := m.handedIn(ctx, owner, asked)
	out := make([]HandedIn, 0, len(found))
	for _, h := range found {
		out = append(out, HandedIn{Quest: h.Quest, Completion: h.Completion, Result: h.Result})
	}
	return out, err
}

// HandIn takes what a quest asks for, smallest stacks first and never worn items, then gives its rewards as Add places them and its pieces as GrantPieces does; any part failing changes nothing.
// Each completion is handed in once: a repeat, however late and whatever its lines, changes nothing and gets the stored reply.
func (m *Module) handInLines(ctx context.Context, actor Actor, in HandInInput) (Result, error) {
	if in.Quest == "" || in.Completion < 1 {
		return Changes{}, kernel.ErrBadCause
	}
	if len(in.Take)+len(in.Give)+len(in.Pieces) > MaxHandInLines {
		return Changes{}, kernel.ErrBadBatchSize
	}
	if in.Gold < 0 {
		return Changes{}, kernel.ErrBadAmount
	}
	for _, p := range in.Pieces {
		if !m.grantable(model.PieceGrant{Piece: p, Cause: model.PieceFromQuest, Ref: in.Quest}) {
			return Changes{}, fmt.Errorf("%w: piece %q has no quest source %q", kernel.ErrBadCause, p, in.Quest)
		}
	}
	for _, t := range in.Take {
		if _, ok := m.content.Item(t.Item); !ok {
			return Changes{}, kernel.ErrUnknownItem
		}
		if t.Quantity < 1 {
			return Changes{}, kernel.ErrBadQuantity
		}
	}
	gives := make([]gamedata.Item, len(in.Give))
	for k, g := range in.Give {
		tmpl, err := m.addable(AddInput{TemplateID: g.TemplateID, Quantity: g.Quantity, Stats: g.Stats})
		if err != nil {
			return Changes{}, err
		}
		gives[k] = tmpl
	}
	fp := in.fingerprint(actor.Character)
	var res Changes
	err := m.store.InTx(ctx, func(uow UnitOfWork) error {
		stored, found, err := uow.HandIns().
			Claim(ctx, actor.Character, Completion{Quest: in.Quest, Completion: in.Completion})
		if err != nil {
			return err
		}
		if found {
			if !bytes.Equal(stored.Fingerprint, fp) {
				m.log.WarnContext(
					ctx,
					"a hand-in repeated with other lines gets its stored reply",
					"character_id",
					actor.Character,
					"quest_id",
					in.Quest,
					"completion",
					in.Completion,
				)
			}
			res = stored.Result
			return nil
		}
		h := HandIn{Quest: in.Quest, Completion: in.Completion, ID: uuidv7.New(), Fingerprint: fp}
		h.Result, err = m.handIn(
			ctx,
			uow,
			actor,
			in,
			gives,
			model.Cause{Type: model.CauseQuest, ID: h.ID, Quest: in.Quest},
		)
		if h.Result, err = revised(ctx, uow, actor.Character, h.Result, err); err != nil {
			return err
		}
		res = h.Result
		return uow.HandIns().Record(ctx, actor.Character, h)
	})
	return res, err
}

// HandedIn is which of the completions asked about the owner handed in, each with its stored reply.
func (m *Module) handedIn(ctx context.Context, owner kernel.CharacterID, asked []Completion) ([]HandIn, error) {
	if len(asked) > MaxHandedIn {
		return nil, kernel.ErrBadBatchSize
	}
	if len(asked) == 0 {
		return nil, nil
	}
	return m.store.HandedIn(ctx, owner, asked)
}

// handIn takes first, so the slots it empties can hold the rewards; the pieces go to the actor's account.
func (m *Module) handIn(
	ctx context.Context,
	uow UnitOfWork,
	actor model.Actor,
	in HandInInput,
	gives []gamedata.Item,
	cause model.Cause,
) (Changes, error) {
	owner := actor.Character
	inv, err := m.lockInventory(ctx, uow, owner)
	if err != nil {
		return Changes{}, err
	}
	now := time.Now()
	var changed []model.Slot
	for _, t := range in.Take {
		slots, err := m.takeStacks(
			ctx,
			uow,
			owner,
			inv,
			t.Item,
			t.Quantity,
			model.EventHandedIn,
			model.NoticeHandedIn,
			cause,
			now,
		)
		if err != nil {
			return Changes{}, err
		}
		changed = merged(changed, slots...)
	}
	for k, g := range in.Give {
		res, err := m.add(ctx, uow, owner, gives[k], g.Quantity, g.Stats, cause)
		if err != nil {
			return Changes{}, err
		}
		changed = merged(changed, res.Changed...)
	}
	var added []string
	for _, p := range in.Pieces {
		ok, err := uow.Wardrobe().
			Grant(ctx, actor.Account, model.PieceGrant{Piece: p, Cause: model.PieceFromQuest, Ref: in.Quest})
		if err != nil {
			return Changes{}, err
		}
		if ok {
			added = append(added, p)
		}
	}
	res := Changes{Changed: changed, Pieces: added}
	if in.Gold > 0 {
		paid, err := m.credit(ctx, uow, owner, GoldRequest{Amount: in.Gold, Cause: model.GoldQuest, CauseID: cause.ID})
		if err != nil {
			return Changes{}, err
		}
		res.Wallet = paid.Wallet
	}
	return res, nil
}

// merged puts each slot in out, in place of the one already there for its tab and slot, so each place shows how it ends.
func merged(out []model.Slot, slots ...model.Slot) []model.Slot {
	for _, sl := range slots {
		if k := slices.IndexFunc(out, func(o model.Slot) bool { return o.Tab == sl.Tab && o.Slot == sl.Slot }); k >= 0 {
			out[k] = sl
			continue
		}
		out = append(out, sl)
	}
	return out
}

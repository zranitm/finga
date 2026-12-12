package item

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	model "finga/internal/model/item"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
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

// QuestCompletion names one completion of a quest.
type QuestCompletion struct {
	Quest      string
	Completion int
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

// HandIn takes what a quest asks for, smallest stacks first and never worn items, then gives its rewards as Add places them and its pieces as GrantPieces does; any part failing changes nothing.
// Each completion is handed in once: a repeat, however late and whatever its lines, changes nothing and gets the stored reply.
func (s *cases) HandIn(ctx context.Context, actor model.Actor, in HandInInput) (Changes, error) {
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
		if !s.grantable(model.PieceGrant{Piece: p, Cause: model.PieceFromQuest, Ref: in.Quest}) {
			return Changes{}, fmt.Errorf("%w: piece %q has no quest source %q", kernel.ErrBadCause, p, in.Quest)
		}
	}
	for _, t := range in.Take {
		if _, ok := s.content.Item(t.Item); !ok {
			return Changes{}, kernel.ErrUnknownItem
		}
		if t.Quantity < 1 {
			return Changes{}, kernel.ErrBadQuantity
		}
	}
	gives := make([]gamedata.Item, len(in.Give))
	for k, g := range in.Give {
		tmpl, err := s.addable(AddInput{TemplateID: g.TemplateID, Quantity: g.Quantity, Stats: g.Stats})
		if err != nil {
			return Changes{}, err
		}
		gives[k] = tmpl
	}
	fp := in.fingerprint(actor.Character)
	var res Changes
	err := s.store.InTx(ctx, func(uow UnitOfWork) error {
		stored, found, err := uow.HandIns().
			Claim(ctx, actor.Character, QuestCompletion{Quest: in.Quest, Completion: in.Completion})
		if err != nil {
			return err
		}
		if found {
			if !bytes.Equal(stored.Fingerprint, fp) {
				s.log.WarnContext(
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
		h.Result, err = s.handIn(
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
func (s *cases) HandedIn(ctx context.Context, owner kernel.CharacterID, asked []QuestCompletion) ([]HandIn, error) {
	if len(asked) > MaxHandedIn {
		return nil, kernel.ErrBadBatchSize
	}
	if len(asked) == 0 {
		return nil, nil
	}
	return s.store.HandedIn(ctx, owner, asked)
}

// handIn takes first, so the slots it empties can hold the rewards; the pieces go to the actor's account.
func (s *cases) handIn(
	ctx context.Context,
	uow UnitOfWork,
	actor model.Actor,
	in HandInInput,
	gives []gamedata.Item,
	cause model.Cause,
) (Changes, error) {
	owner := actor.Character
	inv, err := s.lockInventory(ctx, uow, owner)
	if err != nil {
		return Changes{}, err
	}
	now := time.Now()
	var changed []model.Slot
	for _, t := range in.Take {
		slots, err := s.takeStacks(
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
		res, err := s.add(ctx, uow, owner, gives[k], g.Quantity, g.Stats, cause)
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
		paid, err := s.credit(ctx, uow, owner, GoldInput{Amount: in.Gold, Cause: model.GoldQuest, CauseID: cause.ID})
		if err != nil {
			return Changes{}, err
		}
		res.Wallet = paid.Wallet
	}
	return res, nil
}

// takeStacks takes quantity of a template from the stacks of inv that aren't worn, smallest first, each an event of kind with its notice and the cause, and gives the slots it changed; ErrNotEnoughItems when they hold less. It updates inv's items as it goes, so a second take from the same stacks sees what the first left.
func (s *cases) takeStacks(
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
	var stacks []*model.Item
	held := 0
	for k := range inv {
		if it := &inv[k]; !it.Worn() && it.TemplateID == template && it.Quantity > 0 {
			stacks, held = append(stacks, it), held+it.Quantity
		}
	}
	if held < quantity {
		return nil, kernel.ErrNotEnoughItems
	}
	slices.SortStableFunc(stacks, func(a, b *model.Item) int {
		return cmp.Or(cmp.Compare(a.Quantity, b.Quantity), cmp.Compare(a.Tab, b.Tab), cmp.Compare(a.Slot, b.Slot))
	})
	var changed []model.Slot
	left := quantity
	for _, it := range stacks {
		take := min(it.Quantity, left)
		if err := uow.Events().
			Append(ctx, model.Event{ItemID: it.ID, Kind: kind, QuantityDelta: -take, FromOwner: &owner, Cause: cause, OccurredAt: now}); err != nil {
			return nil, err
		}
		if err := uow.Notices().
			Send(ctx, model.Notice{Kind: notice, Item: *it, Quantity: -take, Cause: cause, OccurredAt: now}); err != nil {
			return nil, err
		}
		it.Quantity -= take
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
		if left -= take; left == 0 {
			break
		}
	}
	return changed, nil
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

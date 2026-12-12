package instance

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"finga/internal/application/world/quests"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/pkg/transient"
)

type questAction uint8

const (
	acceptQuest questAction = iota + 1
	abandonQuest
	handInQuest
)

// questMsg asks to accept, abandon or hand in a quest; done hears the outcome once it applies.
type questMsg struct {
	action questAction
	id     kernel.CharacterID
	conn   string
	npc    string // none for an abandon
	quest  string
	seq    uint32 // the input the client pressed during
	done   chan error
}

// handedInMsg is a hand-in call's answer, for the tick to apply.
type handedInMsg struct {
	id         kernel.CharacterID
	caller     *player // the join that made the call, whose count of calls in flight it ends
	quest      string
	completion int // the TimesFinished it makes
	result     model.HandedIn
	err        error
	done       chan error
}

func (m questMsg) apply(i *Instance) {
	i.atSeq(m.id, m.seq, func() { i.quest(m) }, func(err error) { m.done <- err })
}
func (m handedInMsg) apply(i *Instance) {
	i.settleHandIn(m)
}

// AcceptQuest takes a quest the NPC within reach gives, and returns once it is in the log and saved.
func (i *Instance) AcceptQuest(ctx context.Context, id kernel.CharacterID, conn, npc, quest string, seq uint32) error {
	return i.askQuest(ctx, questMsg{action: acceptQuest, id: id, conn: conn, npc: npc, quest: quest, seq: seq})
}

// AbandonQuest drops an active quest and its progress, and returns once saved; one not active is left as it is.
func (i *Instance) AbandonQuest(ctx context.Context, id kernel.CharacterID, conn, quest string) error {
	return i.askQuest(ctx, questMsg{action: abandonQuest, id: id, conn: conn, quest: quest})
}

// HandInQuest hands a ready quest in to the NPC within reach, and returns once the item module's answer applies.
func (i *Instance) HandInQuest(ctx context.Context, id kernel.CharacterID, conn, npc, quest string, seq uint32) error {
	m := questMsg{action: handInQuest, id: id, conn: conn, npc: npc, quest: quest, seq: seq, done: make(chan error, 1)}
	return i.askItem(ctx, m, m.done, "a hand-in")
}

func (i *Instance) askQuest(ctx context.Context, m questMsg) error {
	m.done = make(chan error, 1)
	return i.ask(ctx, m, m.done)
}

func (i *Instance) quest(m questMsg) {
	if m.action == abandonQuest {
		p, ok := i.players[m.id]
		if !ok || p.Connection != m.conn {
			m.done <- fmt.Errorf("%w: the character is not on this map through that connection", transient.ErrUnavailable)
			return
		}
		m.done <- i.abandon(p, m.quest)
		return
	}
	p, err := i.alive(m.id, m.conn)
	if err != nil {
		m.done <- err
		return
	}
	npc, ok := i.reachable(p, m.npc)
	if !ok {
		m.done <- kernel.ErrNpcOutOfReach
		return
	}
	if m.action == acceptQuest {
		m.done <- i.accept(p, npc, m.quest)
		return
	}
	if err := i.handIn(p, npc, m); err != nil {
		m.done <- err
	}
}

// accept puts a quest the NPC gives in the log with no progress, keeping the count of a repeatable one, and saves at once.
func (i *Instance) accept(p *player, npc gamedata.NPC, id string) error {
	q, ok := i.data.Quest(id)
	if !ok || !slices.Contains(npc.Gives, id) {
		return kernel.ErrQuestUnavailable
	}
	switch quests.Offer(q, i.questsOf(p)).State {
	case model.OfferActive:
		return kernel.ErrQuestAlreadyActive
	case model.OfferFinished:
		return kernel.ErrQuestAlreadyFinished
	case model.OfferUnmet:
		return kernel.ErrQuestConditionsUnmet
	case model.OfferAvailable:
	}
	if quests.Active(p.Quests) >= i.data.MaxActiveQuests() {
		return kernel.ErrTooManyQuests
	}
	p.Quests[id] = model.Quest{
		Status:        model.QuestActive,
		Progress:      make([]int, len(q.Objectives)),
		TimesFinished: p.Quests[id].TimesFinished,
	}
	i.questChanged(p, id, model.QuestAccepted)
	i.checkpoint(p)
	return nil
}

// abandon drops an active quest's progress: one never finished leaves the log, a repeatable one finished before is finished again. It saves at once.
func (i *Instance) abandon(p *player, id string) error {
	q, ok := p.Quests[id]
	switch {
	case !ok || q.Status != model.QuestActive:
		return nil
	case p.handingIn[id]:
		return fmt.Errorf("%w: its hand-in is in flight", transient.ErrUnavailable)
	case q.TimesFinished == 0:
		delete(p.Quests, id)
	default:
		p.Quests[id] = model.Quest{Status: model.QuestFinished, TimesFinished: q.TimesFinished}
	}
	i.questChanged(p, id, model.QuestAbandoned)
	i.checkpoint(p)
	return nil
}

// handIn checks a quest is ready, then has a worker call the item module, whose answer the tick applies: it takes what the quest collects and gives its items, its pieces and its gold in one transaction.
func (i *Instance) handIn(p *player, npc gamedata.NPC, m questMsg) error {
	q, ok := i.data.Quest(m.quest)
	if !ok || !slices.Contains(npc.Takes, m.quest) {
		return kernel.ErrQuestUnavailable
	}
	entry, active := p.Quests[m.quest]
	switch {
	case !active || entry.Status != model.QuestActive || !quests.Ready(q, entry, p.Level):
		return kernel.ErrQuestNotReady
	case p.handingIn[m.quest]:
		return fmt.Errorf("%w: its hand-in is in flight", transient.ErrUnavailable)
	}
	completion := entry.TimesFinished + 1
	take, give := quests.Items(i.data, q, i.between)
	call := model.HandInCall{
		Account:    p.Account,
		Character:  p.ID,
		Quest:      q.ID,
		Completion: completion,
		Take:       take,
		Give:       give,
		Pieces:     q.Rewards.Pieces,
		Gold:       quests.Gold(i.data, q),
	}
	settle := func(ctx context.Context, result model.HandedIn, err error) {
		i.answerTo(
			ctx,
			handedInMsg{
				id:         call.Character,
				caller:     p,
				quest:      q.ID,
				completion: completion,
				result:     result,
				err:        err,
				done:       m.done,
			},
		) // p only as who called, never read here
	}
	submitted := i.deps.ItemCalls.Submit(func(ctx context.Context) {
		result, err := i.callHandIn(ctx, call)
		settle(ctx, result, err)
	}, func(ctx context.Context, err error) { settle(ctx, model.HandedIn{}, err) })
	if !submitted {
		return fmt.Errorf("%w: every item-call worker is busy", transient.ErrUnavailable)
	}
	p.itemCalls++
	if p.handingIn == nil {
		p.handingIn = map[string]bool{}
	}
	p.handingIn[q.ID] = true
	return nil
}

// callHandIn tries the hand-in as retried does; the log hears a hand-in given up.
func (i *Instance) callHandIn(ctx context.Context, call model.HandInCall) (model.HandedIn, error) {
	who := []any{"character_id", call.Character, "quest_id", call.Quest, "completion", call.Completion}
	result, tries, err := retried(
		ctx,
		i.log,
		"hand-in",
		who,
		func(ctx context.Context) (model.HandedIn, error) { return i.deps.HandIns.HandIn(ctx, call) },
	)
	if errors.Is(err, transient.ErrUnavailable) {
		i.log.ErrorContext(
			ctx,
			"hand-in given up; if the item module took it, the next join finishes the quest",
			append(who, "tries", tries, "err", err)...)
	}
	return result, err
}

// settleHandIn finishes the quest once the item module has taken and given, for the character on this map whatever its connection; a refusal changed nothing anywhere. A character gone from the map finishes it at its next join.
func (i *Instance) settleHandIn(m handedInMsg) {
	p, ok := i.players[m.id]
	if ok && p == m.caller {
		p.itemCalls--
		delete(p.handingIn, m.quest)
	}
	switch {
	case m.err != nil:
		m.done <- m.err
	case !ok:
		m.done <- fmt.Errorf("%w: the character left the map before the hand-in applied; its next join finishes the quest", transient.ErrUnavailable)
	default:
		h := m.result
		h.Quest, h.Completion = m.quest, m.completion
		i.handedIn(p, h)
		m.done <- nil
	}
}

// handedIn finishes a completion the item module handed in, unless the log has moved past it: a join's and a reply's for one completion finish it once; the player hears of the pieces it gave.
func (i *Instance) handedIn(p *player, h model.HandedIn) bool {
	entry, ok := p.Quests[h.Quest]
	q, known := i.data.Quest(h.Quest)
	if !ok || !known || entry.Status != model.QuestActive || entry.TimesFinished != h.Completion-1 {
		return false
	}
	i.finish(p, q, h.Completion, h.Items)
	if len(h.Pieces) > 0 {
		p.private = append(p.private, model.PiecesAdded{Pieces: h.Pieces, Cause: model.PieceFromQuest})
	}
	if w := h.Wallet; w != nil {
		p.private = append(
			p.private,
			model.WalletChanged{Balance: w.Balance, Delta: w.Delta, Cause: "quest", Revision: w.Revision},
		)
	}
	return true
}

// finish marks the quest finished for the completion-th time, awards its EXP, tells the player what the items did, saves at once, and asks for the quest's feats.
func (i *Instance) finish(p *player, q gamedata.Quest, completion int, items model.Inventory) {
	p.Quests[q.ID] = model.Quest{Status: model.QuestFinished, TimesFinished: completion}
	i.questChanged(p, q.ID, model.QuestHandedIn)
	if len(items.Slots) > 0 {
		p.private = append(p.private, model.InventoryChanged{Revision: items.Revision, Slots: items.Slots})
	}
	i.award(p, q.Rewards.Exp)
	i.checkpoint(p)
	i.grantFeats(p, func(w gamedata.FeatWhen) bool { return w.Quest == q.ID })
}

// countKill adds the kill to every active kill objective for the mob, of each player who shares the kill's EXP.
func (i *Instance) countKill(killer *player, mob string) {
	for _, p := range i.present(killer, i.deps.Parties.Party(killer.ID)) {
		i.progress(p, gamedata.Kill, mob)
	}
}

// progress adds one to each of p's active objectives of kind for target, up to its count.
func (i *Instance) progress(p *player, kind gamedata.ObjectiveKind, target string) {
	for id, entry := range p.Quests {
		q, ok := i.data.Quest(id)
		if !ok || entry.Status != model.QuestActive {
			continue
		}
		for k, o := range q.Objectives {
			if o.Kind != kind || o.Target != target || k >= len(entry.Progress) || entry.Progress[k] >= o.Count {
				continue
			}
			entry.Progress[k]++
			i.questChanged(p, id, model.QuestProgressed)
		}
	}
}

// questChanged notes a change to tell at the tick's end; several in one tick make one message, with the most telling change.
func (i *Instance) questChanged(p *player, id string, c model.QuestChange) {
	if p.questChanges == nil {
		p.questChanges = map[string]model.QuestChange{}
	}
	p.questChanges[id] = max(p.questChanges[id], c)
}

// tellQuests tells each player the quests that changed this tick, as they stand now.
func (i *Instance) tellQuests() {
	for _, id := range i.order {
		i.tellQuestsOf(i.players[id])
	}
}

// tellQuestsOf queues p's quest changes so far this tick; a hand-off calls it before p leaves the map.
func (i *Instance) tellQuestsOf(p *player) {
	for _, quest := range slices.Sorted(maps.Keys(p.questChanges)) {
		e := model.QuestChanged{ID: quest, Change: p.questChanges[quest]}
		if q, ok := p.Quests[quest]; ok {
			q.Progress = slices.Clone(q.Progress)
			e.Quest = q
		}
		p.private = append(p.private, e)
	}
	clear(p.questChanges)
}

// between picks a whole number from lo to hi with the map's random source, as a drop's roll does.
func (i *Instance) between(lo, hi int) int {
	return min(lo+int(i.roll.Float64()*float64(hi-lo+1)), hi)
}

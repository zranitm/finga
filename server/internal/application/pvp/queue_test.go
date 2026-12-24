package pvp_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/pvp"
	"finga/internal/model/gamedata"
	"finga/internal/model/gamedata/gamedatatest"
	"finga/internal/model/kernel"
	model "finga/internal/model/pvp"
	"finga/pkg/panics"
	"finga/pkg/transient"
)

// world is the world as the matcher sees it: who can't fight, the matches it opened, the bots running, and the builds it was sent, which fail with buildErr; while hold is open, an open waits for it.
type world struct {
	mu       sync.Mutex
	cant     map[kernel.CharacterID]error
	opened   []model.Spec
	bots     int // the opened matches' bots, till a test ends some
	hold     chan struct{}
	builds   map[kernel.CharacterID][]model.Build
	buildErr error
}

// FollowResults has nothing to follow: a test hands the module its results itself.
func (*world) FollowResults(context.Context, func(model.Result)) error { return nil }

func (w *world) SetBuild(_ context.Context, id kernel.CharacterID, b model.Build) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.builds[id] = append(w.builds[id], b)
	return w.buildErr
}

func (w *world) sent(id kernel.CharacterID) []model.Build {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.builds[id])
}

func (w *world) CanFight(_ context.Context, id kernel.CharacterID) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.cant[id]
}

func (w *world) OpenMatch(_ context.Context, spec model.Spec) error {
	w.mu.Lock()
	hold := w.hold
	w.mu.Unlock()
	if hold != nil {
		<-hold
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.opened = append(w.opened, spec)
	for _, side := range spec.Sides {
		for _, p := range side {
			if p.Bot != nil {
				w.bots++
			}
		}
	}
	return nil
}

func (w *world) Bots() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.bots
}

// end ends n of the running matches' bots, as their matches close.
func (w *world) end(n int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.bots -= n
}

// store keeps ratings, matches and builds in memory, as the Postgres store does: the next lost Records store, then fail as a commit whose answer was lost; a match in hold waits for it to close. The board and a profile read modes, ratings by mode; buildErr fails every build read and save.
type store struct {
	mu       sync.Mutex
	ratings  map[kernel.CharacterID]model.Rating
	matches  map[kernel.MatchID]model.Rated
	recorded map[kernel.MatchID]string // each stored match's mode
	stored   map[kernel.MatchID]model.Match
	told     map[kernel.MatchID]map[kernel.CharacterID]bool // the untold fighters since told
	lost     int
	lock     sync.Mutex // the ratings' lock, held by a transaction until it ends
	modes    map[string]map[kernel.CharacterID]model.Rating
	builds   map[kernel.CharacterID]model.Build
	buildErr error
	boards   int                                  // the boards read
	stall    map[kernel.CharacterID]bool          // whose build reads hang till their ctx ends
	stalled  map[kernel.CharacterID]time.Duration // how long each hung read lasted
	hang     bool                                 // board reads hang till their ctx ends
}

func newStore() *store {
	return &store{
		ratings:  map[kernel.CharacterID]model.Rating{},
		matches:  map[kernel.MatchID]model.Rated{},
		recorded: map[kernel.MatchID]string{},
		stored:   map[kernel.MatchID]model.Match{},
		told:     map[kernel.MatchID]map[kernel.CharacterID]bool{},
		modes:    map[string]map[kernel.CharacterID]model.Rating{},
		builds:   map[kernel.CharacterID]model.Build{},
		stall:    map[kernel.CharacterID]bool{},
		stalled:  map[kernel.CharacterID]time.Duration{},
	}
}

func (s *store) Ratings(_ context.Context, id kernel.CharacterID) (map[string]model.Rating, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]model.Rating{}
	for mode, rs := range s.modes {
		if r, ok := rs[id]; ok {
			out[mode] = r
		}
	}
	return out, nil
}

func (s *store) Board(ctx context.Context, mode string, most int) ([]model.Ranked, error) {
	s.mu.Lock()
	s.boards++
	hang := s.hang
	s.mu.Unlock()
	if hang {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []model.Ranked
	for id, r := range s.modes[mode] {
		if r.Placed {
			out = append(out, model.Ranked{Character: id, Rating: r})
		}
	}
	slices.SortFunc(out, func(a, b model.Ranked) int {
		return cmp.Or(cmp.Compare(b.Rating.Shown, a.Rating.Shown), slices.Compare(a.Character[:], b.Character[:]))
	})
	return out[:min(most, len(out))], nil
}

func (s *store) Above(_ context.Context, mode string, shown int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, r := range s.modes[mode] {
		if r.Placed && r.Shown > shown {
			n++
		}
	}
	return n, nil
}

func (s *store) Build(ctx context.Context, id kernel.CharacterID) (model.Build, bool, error) {
	s.mu.Lock()
	stall := s.stall[id]
	s.mu.Unlock()
	if stall {
		start := time.Now()
		<-ctx.Done()
		s.mu.Lock()
		s.stalled[id] = time.Since(start)
		s.mu.Unlock()
		return model.Build{}, false, ctx.Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.builds[id]
	return b, ok, s.buildErr
}

func (s *store) PutBuild(_ context.Context, id kernel.CharacterID, b model.Build) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.buildErr != nil {
		return 0, s.buildErr
	}
	b.Revision = s.builds[id].Revision + 1
	s.builds[id] = b
	return b.Revision, nil
}

// characters are the characters pvp reads: whose, their class, world bar and traits, and names.
type characters struct {
	mu sync.Mutex
	of map[kernel.CharacterID]model.Character
	as map[kernel.CharacterID]model.Named
}

func (c *characters) Character(_ context.Context, id kernel.CharacterID) (model.Character, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, ok := c.of[id]
	if !ok {
		return model.Character{}, kernel.ErrCharacterNotFound
	}
	return ch, nil
}

func (c *characters) Owned(
	ctx context.Context,
	account kernel.AccountID,
	id kernel.CharacterID,
) (model.Character, error) {
	ch, err := c.Character(ctx, id)
	if err == nil && ch.Account != account {
		return model.Character{}, kernel.ErrCharacterNotFound
	}
	return ch, err
}

func (c *characters) Names(_ context.Context, ids []kernel.CharacterID) (map[kernel.CharacterID]model.Named, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := map[kernel.CharacterID]model.Named{}
	for _, id := range ids {
		if n, ok := c.as[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

func (s *store) Rating(_ context.Context, id kernel.CharacterID, _ string) (model.Rating, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.ratings[id]
	return r, ok, nil
}

// InTx runs fn over staged writes, which land only if fn returns nil; the ratings it locks stay locked until it returns, so two matches over one character run one after the other, and a write without the lock is an error. A lost commit lands and then fails, as a commit whose answer was lost does.
func (s *store) InTx(_ context.Context, fn func(pvp.Tx) error) error {
	tx := &fakeTx{s: s}
	defer tx.unlock()
	if err := fn(tx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if tx.match != nil {
		s.matches[tx.match.ID] = model.Rated{Fighters: tx.fighters, After: tx.after}
		s.recorded[tx.match.ID], s.stored[tx.match.ID] = tx.match.Mode, *tx.match
	}
	maps.Copy(s.ratings, tx.after)
	if tx.match != nil {
		if s.modes[tx.match.Mode] == nil {
			s.modes[tx.match.Mode] = map[kernel.CharacterID]model.Rating{}
		}
		maps.Copy(s.modes[tx.match.Mode], tx.after)
	}
	if s.lost > 0 {
		s.lost--
		return fmt.Errorf("%w: the commit's answer was lost", transient.ErrUnavailable)
	}
	return nil
}

// fakeTx is one transaction of the store.
type fakeTx struct {
	s        *store
	locked   bool
	match    *model.Match
	fighters []model.Fighter
	after    map[kernel.CharacterID]model.Rating
}

func (t *fakeTx) unlock() {
	if t.locked {
		t.s.lock.Unlock()
	}
}

func (t *fakeTx) LockRatings(
	_ context.Context,
	_ string,
	characters []kernel.CharacterID,
) (map[kernel.CharacterID]model.Rating, error) {
	t.s.lock.Lock()
	t.locked = true
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	had := map[kernel.CharacterID]model.Rating{}
	for _, c := range characters {
		if r, ok := t.s.ratings[c]; ok {
			had[c] = r
		}
	}
	return had, nil
}

func (t *fakeTx) InsertMatch(
	_ context.Context,
	m model.Match,
	fighters []model.Fighter,
) ([]model.Fighter, bool, error) {
	if !t.locked {
		return nil, false, errors.New("a match stored without the ratings locked")
	}
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	if done, ok := t.s.matches[m.ID]; ok {
		var out []model.Fighter
		for _, f := range done.Fighters {
			if !f.Character.IsZero() {
				r := t.s.ratings[f.Character]
				f.After = model.Rating{
					Mu:      f.After.Mu,
					Sigma:   f.After.Sigma,
					Matches: r.Matches,
					Wins:    r.Wins,
					Losses:  r.Losses,
					Draws:   r.Draws,
				}
				f.Before = model.Rating{Mu: f.Before.Mu, Sigma: f.Before.Sigma}
				out = append(out, f)
			}
		}
		return out, false, nil
	}
	t.match, t.fighters = &m, fighters
	return fighters, true, nil
}

func (t *fakeTx) PutRatings(_ context.Context, _ string, ratings map[kernel.CharacterID]model.Rating) error {
	if !t.locked {
		return errors.New("ratings written without them locked")
	}
	t.after = ratings
	return nil
}

func (s *store) Untold(_ context.Context, id kernel.CharacterID) ([]model.Untold, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []model.Untold
	for mid, rated := range s.matches {
		for _, f := range rated.Fighters {
			if f.Untold && f.Character == id && !s.told[mid][id] {
				m := s.stored[mid]
				out = append(
					out,
					model.Untold{
						Match:  mid,
						Mode:   m.Mode,
						Ended:  m.Ended,
						Winner: m.Winner,
						Side:   f.Side,
						Left:   f.Left,
					},
				)
			}
		}
	}
	return out, nil
}

func (s *store) MarkTold(_ context.Context, id kernel.CharacterID, matches []kernel.MatchID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range matches {
		if s.told[m] == nil {
			s.told[m] = map[kernel.CharacterID]bool{}
		}
		s.told[m][id] = true
	}
	return nil
}

// notes is the module's push port: it keeps what each player is told, and hears every player but those it was made offline.
type notes struct {
	mu      sync.Mutex
	got     map[kernel.CharacterID][]any
	offline map[kernel.CharacterID]bool // players no connection holds, so a push to them is not heard
}

func (n *notes) Push(to kernel.Address, d pvp.Delivery) bool {
	id, _ := to.Character()
	n.mu.Lock()
	defer n.mu.Unlock()
	n.got[id] = append(n.got[id], d)
	return !n.offline[id]
}

func (n *notes) of(id kernel.CharacterID) []any {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.got[id])
}

// goOffline makes the pushes to id unheard, as for a player with no connection.
func (n *notes) goOffline(id kernel.CharacterID) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.offline[id] = true
}

// last is the latest delivery of type T to id.
func (n *notes) last[T pvp.Delivery](id kernel.CharacterID) (T, bool) {
	var zero T
	for _, d := range slices.Backward(n.of(id)) {
		if d, ok := d.(T); ok {
			return d, true
		}
	}
	return zero, false
}

// social is the parties as the queue sees them; after runs once, after the next read, and fail fails every read.
type social struct {
	mu      sync.Mutex
	parties []model.Party
	after   func()
	fail    error
}

func (s *social) PartyOf(_ context.Context, id kernel.CharacterID) (model.Party, bool, error) {
	s.mu.Lock()
	var party model.Party
	ok := false
	for _, p := range s.parties {
		if slices.ContainsFunc(p.Members, func(m model.Player) bool { return m.ID == id }) {
			party, ok = p, true
			break
		}
	}
	after, fail := s.after, s.fail
	s.after = nil
	s.mu.Unlock()
	if after != nil {
		after()
	}
	return party, ok, fail
}

// FollowParties is the module's to run; a test calls PartyChanged, PartyLeft and Resync itself.
func (*social) FollowParties(
	context.Context,
	func([]kernel.CharacterID),
	func(kernel.CharacterID),
	func(context.Context),
) {
}

type fixture struct {
	svc     *pvp.Module
	world   *world
	store   *store
	chars   *characters
	items   *items
	notes   *notes
	social  *social
	data    *gamedata.Data
	carried *time.Duration // the time since the matcher last ran
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	return seeded(t, 1)
}

// seeded is a fixture whose bots are drawn from seed.
func seeded(t *testing.T, seed uint64) fixture {
	t.Helper()
	return seededWith(t, seed, gamedatatest.Shipped(t))
}

// seededWith is a fixture over data whose bots are drawn from seed.
func seededWith(t *testing.T, seed uint64, data *gamedata.Data) fixture {
	t.Helper()
	f := fixture{
		world:   &world{cant: map[kernel.CharacterID]error{}, builds: map[kernel.CharacterID][]model.Build{}},
		store:   newStore(),
		chars:   &characters{of: map[kernel.CharacterID]model.Character{}, as: map[kernel.CharacterID]model.Named{}},
		items:   &items{has: map[kernel.AccountID]map[string]bool{}},
		notes:   &notes{got: map[kernel.CharacterID][]any{}, offline: map[kernel.CharacterID]bool{}},
		social:  &social{},
		data:    data,
		carried: new(time.Duration),
	}
	log := slog.New(slog.DiscardHandler)
	f.svc = pvp.NewModuleSeeded(
		log,
		panics.NewRecorder(log, nil),
		data,
		f.store,
		pvp.Ports{World: f.world, Social: f.social, Characters: f.chars, Items: f.items, Push: f.notes},
		rand.New(rand.NewPCG(seed, 2)), //nolint:gosec // a test's bots
	)
	return f
}

// wait lets d pass as the matcher's tick would: the matcher runs after each whole second since the last, as it does each second in the module.
func (f fixture) wait(d time.Duration) {
	for ; d > 0; d -= time.Second {
		step := min(d, time.Second)
		wait(step)
		if *f.carried += step; *f.carried >= time.Second {
			*f.carried -= time.Second
			f.svc.Match(time.Now())
			synctest.Wait()
		}
	}
}

func wait(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

// Two players near in rating are paired as soon as the matcher runs, and both accepting opens their match a side each.
func TestTwoPlayersNearInRatingMeet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		ayla, robin := kernel.NewCharacterID(), kernel.NewCharacterID()
		for _, id := range []kernel.CharacterID{ayla, robin} {
			if err := f.svc.Queue(ctx, model.Player{ID: id}, "duel"); err != nil {
				t.Fatal(err)
			}
		}
		if q, ok := f.notes.last[pvp.Queued](ayla); !ok || q.Mode != "duel" {
			t.Fatalf("Ayla heard %+v, want queued for duel", f.notes.of(ayla))
		}
		f.wait(time.Second)
		offer, ok := f.notes.last[pvp.Offered](ayla)
		if other, _ := f.notes.last[pvp.Offered](
			robin,
		); !ok || offer.Bots != 0 || offer.Offer != other.Offer ||
			offer.Until != f.data.Pvp().Queue.Offer {
			t.Fatalf("offers %+v and %+v, want one for both, no bots", offer, other)
		}
		for _, id := range []kernel.CharacterID{ayla, robin} {
			if err := f.svc.Answer(ctx, id, offer.Offer, true); err != nil {
				t.Fatal(err)
			}
		}
		if len(f.world.opened) != 1 {
			t.Fatalf("opened %+v, want one match", f.world.opened)
		}
		spec := f.world.opened[0]
		if spec.Mode != "duel" || len(spec.Sides[0]) != 1 || len(spec.Sides[1]) != 1 ||
			spec.Sides[0][0].Character == spec.Sides[1][0].Character {
			t.Fatalf("spec %+v, want Ayla and Robin a side each", spec)
		}
		if err := f.svc.LeaveQueue(ctx, ayla); !errors.Is(err, kernel.ErrPvpNotQueued) {
			t.Fatalf("leaving after the match opened: %v, want ErrNotQueued", err)
		}
	})
}

// Players far apart wait, their windows widening each second, until they reach each other — or bots_after, whichever comes first.
func TestAWindowWidensUntilTheyMeet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		ayla, robin := kernel.NewCharacterID(), kernel.NewCharacterID()
		f.store.ratings[ayla] = model.Rating{Mu: 25, Sigma: 3}
		f.store.ratings[robin] = model.Rating{Mu: 27.5, Sigma: 3} // 2.5 apart: the window reaches it after 2.5 s
		for _, id := range []kernel.CharacterID{ayla, robin} {
			if err := f.svc.Queue(context.Background(), model.Player{ID: id}, "duel"); err != nil {
				t.Fatal(err)
			}
		}
		f.wait(2 * time.Second)
		if _, ok := f.notes.last[pvp.Offered](ayla); ok {
			t.Fatal("paired before their windows reached each other")
		}
		f.wait(time.Second)
		if o, ok := f.notes.last[pvp.Offered](ayla); !ok || o.Bots != 0 {
			t.Fatalf("after 3 s: %+v, want an offer against Robin", f.notes.of(ayla))
		}
	})
}

// A player alone past bots_after is offered a match against a bot of the tier nearest their mu − sigma, with a class, a name and a build from the data.
func TestAPlayerAloneMeetsABot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		ayla := kernel.NewCharacterID()
		if err := f.svc.Queue(context.Background(), model.Player{ID: ayla}, "duel"); err != nil {
			t.Fatal(err)
		}
		bots := f.data.Pvp().Queue.BotsAfter
		f.wait(bots - time.Second)
		if _, ok := f.notes.last[pvp.Offered](ayla); ok {
			t.Fatal("offered bots before bots_after")
		}
		f.wait(time.Second)
		offer, ok := f.notes.last[pvp.Offered](ayla)
		if !ok || offer.Bots != 1 {
			t.Fatalf("Ayla heard %+v, want an offer with a bot", f.notes.of(ayla))
		}
		if err := f.svc.Answer(context.Background(), ayla, offer.Offer, true); err != nil {
			t.Fatal(err)
		}
		bot := f.world.opened[0].Sides[1][0].Bot
		// A new player's mu − sigma is 25 − 8.333: the novice tier's 15 is nearest.
		if bot == nil || bot.Tier != "novice" || bot.Name == "" || len(bot.Bar) != gamedata.BarKeys || bot.ID.IsZero() {
			t.Fatalf("bot %+v, want a novice with a name and a build", bot)
		}
	})
}

// A decline takes its player out of the queue, and the other goes back with their wait kept: bots come at bots_after from when they first joined.
func TestADeclineSendsOneOutAndTheOtherBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		ayla, robin := kernel.NewCharacterID(), kernel.NewCharacterID()
		for _, id := range []kernel.CharacterID{ayla, robin} {
			if err := f.svc.Queue(ctx, model.Player{ID: id}, "duel"); err != nil {
				t.Fatal(err)
			}
		}
		f.wait(time.Second)
		offer, _ := f.notes.last[pvp.Offered](ayla)
		if err := f.svc.Answer(ctx, robin, offer.Offer, false); err != nil {
			t.Fatal(err)
		}
		if g, _ := f.notes.last[pvp.OfferGone](robin); g.Requeued {
			t.Fatal("the decliner is back in the queue")
		}
		if u, ok := f.notes.last[pvp.Unqueued](robin); !ok || u.Reason != pvp.UnqueueDeclined {
			t.Fatalf("Robin heard %+v, want unqueued for declining", f.notes.of(robin))
		}
		if g, ok := f.notes.last[pvp.OfferGone](ayla); !ok || !g.Requeued || g.Reason != pvp.GoneDeclined {
			t.Fatalf("Ayla heard %+v, want back in the queue", f.notes.of(ayla))
		}
		if err := f.svc.Answer(ctx, ayla, offer.Offer, true); !errors.Is(err, kernel.ErrPvpOfferGone) {
			t.Fatalf("accepting a declined offer: %v, want ErrOfferGone", err)
		}
		f.wait(
			f.data.Pvp().Queue.BotsAfter - time.Second,
		) // bots_after since she joined, a second less since she went back
		if o, _ := f.notes.last[pvp.Offered](ayla); o.Bots != 1 {
			t.Fatal("the wait didn't count from when Ayla first joined")
		}
	})
}

// An offer not accepted in time lapses: those who accepted go back to the queue, the rest out.
func TestAnOfferLapses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		ayla, robin := kernel.NewCharacterID(), kernel.NewCharacterID()
		for _, id := range []kernel.CharacterID{ayla, robin} {
			if err := f.svc.Queue(ctx, model.Player{ID: id}, "duel"); err != nil {
				t.Fatal(err)
			}
		}
		f.wait(time.Second)
		offer, _ := f.notes.last[pvp.Offered](ayla)
		if err := f.svc.Answer(ctx, ayla, offer.Offer, true); err != nil {
			t.Fatal(err)
		}
		f.wait(f.data.Pvp().Queue.Offer)
		if u, ok := f.notes.last[pvp.Unqueued](robin); !ok || u.Reason != pvp.UnqueueLapsed {
			t.Fatalf("Robin heard %+v, want out for letting it lapse", f.notes.of(robin))
		}
		if g, ok := f.notes.last[pvp.OfferGone](ayla); !ok || !g.Requeued || g.Reason != pvp.GoneLapsed {
			t.Fatalf("Ayla heard %+v, want back in the queue", f.notes.of(ayla))
		}
		if len(f.world.opened) != 0 {
			t.Fatal("a lapsed offer opened a match")
		}
	})
}

// Queueing is refused for an unknown mode, twice, or when the world says no; a dead player's accept is refused and the offer stands.
func TestQueueRefusals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		ayla, bruno := kernel.NewCharacterID(), kernel.NewCharacterID()
		if err := f.svc.Queue(ctx, model.Player{ID: ayla}, "ffa"); !errors.Is(err, kernel.ErrPvpUnknownMode) {
			t.Fatalf("an unknown mode: %v", err)
		}
		if err := f.svc.Queue(ctx, model.Player{ID: ayla}, "duel"); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.Queue(ctx, model.Player{ID: ayla}, "duel"); !errors.Is(err, kernel.ErrPvpAlreadyQueued) {
			t.Fatalf("queueing twice: %v", err)
		}
		inMatch := errors.New("in a match")
		f.world.cant[bruno] = inMatch
		if err := f.svc.Queue(ctx, model.Player{ID: bruno}, "duel"); !errors.Is(err, inMatch) {
			t.Fatalf("the world's no: %v", err)
		}
		if err := f.svc.LeaveQueue(ctx, bruno); !errors.Is(err, kernel.ErrPvpNotQueued) {
			t.Fatalf("leaving no queue: %v", err)
		}
		if err := f.svc.LeaveQueue(ctx, ayla); err != nil {
			t.Fatal(err)
		}
		if u, ok := f.notes.last[pvp.Unqueued](ayla); !ok || u.Reason != pvp.UnqueueLeft {
			t.Fatalf("Ayla heard %+v, want unqueued for leaving", f.notes.of(ayla))
		}
	})
}

// An outcome rates its players once, bots keeping theirs, and tells each their result and rating's change; told again, it does nothing.
func TestAnOutcomeRatesItsPlayersOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		ayla := kernel.NewCharacterID()
		r := model.Result{
			Match: kernel.NewMatchID(), Mode: "duel", Winner: 1, Wins: [2]int{2, 1},
			Sides: [2][]model.Outcome{{{Character: ayla}}, {{Tier: "novice"}}},
		}
		f.svc.Record(context.Background(), r)
		e, ok := f.notes.last[pvp.Ended](ayla)
		if !ok || e.Outcome != pvp.Win || e.Wins != [2]int{2, 1} || e.Rating == nil {
			t.Fatalf("Ayla heard %+v, want her win with its rating", f.notes.of(ayla))
		}
		if e.Rating.Before != 1000 || e.Rating.After <= e.Rating.Before ||
			e.Rating.PlacementLeft != f.data.Pvp().Rating.Placement-1 ||
			e.Rating.RankBefore != "bronze" {
			t.Fatalf("rating change %+v", *e.Rating)
		}
		rt := f.store.ratings[ayla]
		if rt.Matches != 1 || rt.Wins != 1 || rt.Mu <= 25 || rt.Sigma >= 8.333 {
			t.Fatalf("Ayla's row %+v", rt)
		}
		rows := f.store.matches[r.Match].Fighters
		if len(rows) != 2 || rows[1].Tier != "novice" || rows[1].Before != rows[1].After || rows[1].Before.Sigma != 1 {
			t.Fatalf("fighters %+v, want the bot at its tier, unchanged", rows)
		}
		f.svc.Record(context.Background(), r)
		again, _ := f.notes.last[pvp.Ended](ayla)
		if f.store.ratings[ayla] != rt || again.Rating == nil || *again.Rating != *e.Rating {
			t.Fatalf(
				"a repeat moved the rating to %+v, or told %+v; want it kept and told as before, %+v",
				f.store.ratings[ayla],
				again.Rating,
				*e.Rating,
			)
		}
	})
}

// pvp.md section 10: a battle, unrated, counts each player's record under its own mode and moves no rating, a leaver's either, and never places it; each hears the score, with no rating change.
func TestABattleCountsTheRecordAndMovesNoRating(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		ayla, bram := kernel.NewCharacterID(), kernel.NewCharacterID()
		placement := f.data.Pvp().Rating.Placement
		for k := range placement {
			r := model.Result{
				Match:  kernel.NewMatchID(),
				Mode:   "battle",
				Winner: 1,
				Score:  [2]int{1000, 640},
				Sides: [2][]model.Outcome{
					{{Character: ayla}, {Tier: "novice"}},
					{{Character: bram, Left: true}, {Tier: "adept"}},
				},
			}
			f.svc.Record(context.Background(), r)
			if f.store.recorded[r.Match] != "battle" {
				t.Fatalf("stored under %q; want the battle's own mode", f.store.recorded[r.Match])
			}
			a, b := f.store.ratings[ayla], f.store.ratings[bram]
			fresh := model.Rating{Mu: f.data.Pvp().Rating.Mu, Sigma: f.data.Pvp().Rating.Sigma}
			if a.Mu != fresh.Mu || a.Sigma != fresh.Sigma || b.Mu != fresh.Mu || b.Sigma != fresh.Sigma {
				t.Fatalf("after %d battles Ayla %+v, Bram the leaver %+v; want mu and sigma as they started", k+1, a, b)
			}
			if a.Matches != k+1 || a.Wins != k+1 || b.Losses != k+1 || a.Placed || b.Placed {
				t.Fatalf("after %d battles Ayla %+v, Bram %+v; want the record counted, never placed", k+1, a, b)
			}
			e, ok := f.notes.last[pvp.Ended](ayla)
			if !ok || e.Outcome != pvp.Win || !e.Battle || e.Score != r.Score || e.Rating != nil {
				t.Fatalf("Ayla heard %+v; want her win with the score and no rating", e)
			}
		}
	})
}

// Two matches over one character, ended at once, rate one after the other under the ratings' lock: the second starts from what the first left, so both land in the character's row.
func TestTwoMatchesOverOneCharacterRateOneAfterTheOther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		ayla := kernel.NewCharacterID()
		var done sync.WaitGroup
		for range 2 {
			done.Go(func() {
				f.svc.Record(context.Background(), model.Result{
					Match: kernel.NewMatchID(), Mode: "duel", Winner: 1,
					Sides: [2][]model.Outcome{{{Character: ayla}}, {{Tier: "novice"}}},
				})
			})
		}
		done.Wait()
		if rt := f.store.ratings[ayla]; rt.Matches != 2 || rt.Wins != 2 {
			t.Fatalf("Ayla's row %+v, want both wins counted", rt)
		}
	})
}

// A store whose commit landed but whose answer was lost is tried again, finds the match stored, and tells each player the rating as stored: one MatchEnded, rated.
func TestALostCommitStillTellsTheRating(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		f.store.lost = 1
		ayla := kernel.NewCharacterID()
		f.svc.Record(
			context.Background(),
			model.Result{
				Match:  kernel.NewMatchID(),
				Mode:   "duel",
				Winner: 2,
				Sides:  [2][]model.Outcome{{{Character: ayla}}, {{Tier: "novice"}}},
			},
		)
		var ended []pvp.Ended
		for _, d := range f.notes.of(ayla) {
			if e, ok := d.(pvp.Ended); ok {
				ended = append(ended, e)
			}
		}
		if len(ended) != 1 || ended[0].Outcome != pvp.Loss || ended[0].Rating == nil ||
			ended[0].Rating.After >= ended[0].Rating.Before ||
			ended[0].Rating.PlacementLeft != f.data.Pvp().Rating.Placement-1 {
			t.Fatalf("Ayla heard %+v, want one loss with its rating", ended)
		}
	})
}

// The bot takes no name of a player in the match: each name bots use, given to the player, is never the bot's.
func TestABotIsNamedUnlikeItsOpponent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		for k, name := range f.data.Pvp().Bots.Names {
			id := kernel.NewCharacterID()
			if err := f.svc.Queue(ctx, model.Player{ID: id, Name: name}, "duel"); err != nil {
				t.Fatal(err)
			}
			f.wait(f.data.Pvp().Queue.BotsAfter)
			offer, ok := f.notes.last[pvp.Offered](id)
			if !ok {
				t.Fatalf("%s got no offer", name)
			}
			if err := f.svc.Answer(ctx, id, offer.Offer, true); err != nil {
				t.Fatal(err)
			}
			if bot := f.world.opened[k].Sides[1][0].Bot; bot.Name == name {
				t.Fatalf("the bot against %s took their name", name)
			}
		}
	})
}

// From the last accept until the world has opened the match, its players can't queue again: the world doesn't know they're in it yet.
func TestNoQueueingWhileAMatchOpens(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		ayla := kernel.NewCharacterID()
		if err := f.svc.Queue(ctx, model.Player{ID: ayla}, "duel"); err != nil {
			t.Fatal(err)
		}
		f.wait(f.data.Pvp().Queue.BotsAfter)
		offer, _ := f.notes.last[pvp.Offered](ayla)
		f.world.mu.Lock()
		f.world.hold = make(chan struct{})
		f.world.mu.Unlock()
		accepted := make(chan error, 1)
		go func() { accepted <- f.svc.Answer(ctx, ayla, offer.Offer, true) }()
		synctest.Wait()
		if err := f.svc.Queue(ctx, model.Player{ID: ayla}, "duel"); !errors.Is(err, kernel.ErrPvpInMatch) {
			t.Fatalf("queueing while the match opens: %v, want ErrInMatch", err)
		}
		close(f.world.hold)
		if err := <-accepted; err != nil {
			t.Fatal(err)
		}
		if err := f.svc.Queue(ctx, model.Player{ID: ayla}, "duel"); err != nil {
			t.Fatalf("queueing once it's open, as the world allows: %v", err)
		}
	})
}

// The matcher never opens a match of bots alone, which a match instance would run to its end: bots fill only the places of players still waiting, so a player who leaves before their bot, declines it, or lets it lapse takes that match with them, and one sent back by another's decline still meets a bot of their own.
func TestTheMatcherNeverOpensAMatchOfBotsAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t)
		ctx := context.Background()
		q := f.data.Pvp().Queue
		queue := func(name string) kernel.CharacterID {
			id := kernel.NewCharacterID()
			if err := f.svc.Queue(ctx, model.Player{ID: id, Name: name}, "duel"); err != nil {
				t.Fatal(err)
			}
			return id
		}
		answer := func(id kernel.CharacterID, accept bool) {
			offer, ok := f.notes.last[pvp.Offered](id)
			if !ok {
				t.Fatalf("no offer for %v: %+v", id, f.notes.of(id))
			}
			if err := f.svc.Answer(ctx, id, offer.Offer, accept); err != nil {
				t.Fatal(err)
			}
		}
		ayla := queue("Ayla")
		f.wait(q.BotsAfter - time.Second)
		if err := f.svc.LeaveQueue(ctx, ayla); err != nil {
			t.Fatal(err)
		}
		robin := queue("Robin")
		f.wait(q.BotsAfter)
		answer(robin, false)
		cleo := queue("Cleo")
		f.wait(q.BotsAfter + q.Offer + time.Second)
		if _, ok := f.notes.last[pvp.Offered](cleo); !ok {
			t.Fatal("Cleo had no bot to let lapse")
		}
		dan := queue("Dan")
		f.wait(q.BotsAfter)
		answer(dan, true)
		eve, finn := queue("Eve"), queue("Finn")
		f.wait(time.Second)
		answer(eve, true)
		answer(finn, false)
		f.wait(q.BotsAfter)
		answer(eve, true)
		f.wait(q.BotsAfter + q.Offer)

		accepted := map[kernel.CharacterID]bool{dan: true, eve: true}
		if len(f.world.opened) != 2 {
			t.Fatalf("opened %+v, want Dan's and Eve's against bots", f.world.opened)
		}
		for _, spec := range f.world.opened {
			players := 0
			for _, side := range spec.Sides {
				for _, fr := range side {
					if fr.Bot == nil {
						players++
						if !accepted[fr.Character] {
							t.Fatalf("%v is in %+v without accepting", fr.Character, spec)
						}
					}
				}
			}
			if players == 0 {
				t.Fatalf("opened a match of bots alone: %+v", spec)
			}
		}
	})
}

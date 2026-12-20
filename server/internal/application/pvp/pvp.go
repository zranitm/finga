// Package pvp is the pvp module's facade: the queue, offers, ratings, the board and arena builds; its types and kernel errors are the module's contract.
package pvp

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"time"

	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/pkg/hub"
	"finga/pkg/panics"
)

// pushQueue bounds the stream of pvp pushes.
const pushQueue = 4096

// Module is the pvp module; every call to it goes through these methods.
type Module struct {
	svc    *cases
	pushes *hub.Hub[Told]
	world  WorldFeed
	social Social
}

// Ports are the other modules as the pvp module calls them.
type Ports struct {
	World      WorldFeed
	Social     Social
	Characters Characters
	Items      Items // ranks' pieces go to the wardrobe
}

// New builds the module; the queue lives in memory, so a restart empties it.
func New(log *slog.Logger, rec *panics.Recorder, data *gamedata.Data, store Store, ports Ports) *Module {
	pushes := hub.New[Told](pushQueue)
	world, social := ports.World, ports.Social
	svc := newCases(casesDeps{
		Data:       data,
		World:      world,
		Social:     social,
		Characters: ports.Characters,
		Store:      store,
		Items:      ports.Items,
		Notifier:   notifier{pushes},
		Logger:     log,
		Panics:     rec,
		Rand: rand.New(
			rand.NewPCG(rand.Uint64(), rand.Uint64()),
		), //nolint:gosec // bots' classes and names, not a secret
	})
	return &Module{svc: svc, pushes: pushes, world: world, social: social}
}

// Match lapses the offers past their time as of now, then matches each mode's waiting tickets; the caller runs it each second.
func (m *Module) Match(now time.Time) { m.svc.Match(now) }

// FollowParties follows social's parties until ctx ends, keeping the queued parties as they change.
func (m *Module) FollowParties(ctx context.Context) error {
	m.social.FollowParties(ctx, m.svc.PartyChanged, m.svc.Resync)
	return nil
}

// FollowResults hands record each of the world's match results until ctx ends.
func (m *Module) FollowResults(ctx context.Context, record func(Result)) error {
	return m.world.FollowResults(ctx, record)
}

// Record stores a match's result and its ratings once, then tells each of its players how it went.
func (m *Module) Record(ctx context.Context, r Result) { m.svc.Record(ctx, r) }

// Queue puts the character in a mode's queue.
func (m *Module) Queue(ctx context.Context, p Player, mode string) error {
	return m.svc.Queue(ctx, p, mode)
}

// LeaveQueue takes the character out of the queue, declining an offer standing.
func (m *Module) LeaveQueue(ctx context.Context, who kernel.CharacterID) error {
	return m.svc.Leave(ctx, who)
}

// Answer accepts or declines an offer.
func (m *Module) Answer(ctx context.Context, who kernel.CharacterID, offer string, accept bool) error {
	return m.svc.Answer(ctx, who, offer, accept)
}

// Offline takes a character who went offline out of the queue.
func (m *Module) Offline(who kernel.CharacterID) { m.svc.Offline(who) }

// SetBuild saves the arena build of one of the account's characters, which their match, if they're in one, fights with from its next round.
func (m *Module) SetBuild(
	ctx context.Context,
	account kernel.AccountID,
	id kernel.CharacterID,
	bar []string,
	traits map[string]string,
) error {
	return m.svc.SetBuild(ctx, account, id, bar, traits)
}

// Profile is one of the account's characters' standing in each rated mode, and their arena build.
func (m *Module) Profile(ctx context.Context, account kernel.AccountID, id kernel.CharacterID) (Profile, error) {
	return m.svc.Profile(ctx, account, id)
}

// Leaderboard is a rated mode's top placed characters, highest first.
func (m *Module) Leaderboard(ctx context.Context, mode string) ([]Row, error) {
	return m.svc.Leaderboard(ctx, mode)
}

// Missed is what the character missed while away, for their Welcome: the newest matches that ended without them, and the older ones it counts.
func (m *Module) Missed(ctx context.Context, id kernel.CharacterID) (Missed, error) {
	return m.svc.Missed(ctx, id)
}

// Told marks the character told of matches' outcomes, which a node handed them.
func (m *Module) Told(ctx context.Context, id kernel.CharacterID, matches []kernel.MatchID) error {
	return m.svc.Told(ctx, id, matches)
}

// Subscribe opens the pushes from now on: every player's, which the server hands to those it has; a newer one closes the older, as a full queue does.
func (m *Module) Subscribe() *hub.Sub[Told] {
	return m.pushes.Subscribe(hub.Sole)
}

// notifier sends each push to every node; it never blocks.
type notifier struct{ pushes *hub.Hub[Told] }

// Tell sends event for to.
func (n notifier) Tell(to kernel.CharacterID, event Delivery) {
	n.pushes.Broadcast(Told{To: to, Delivery: event})
}

// TellAway sends event for to, of a match that ended while they were away.
func (n notifier) TellAway(to kernel.CharacterID, event Delivery, match kernel.MatchID) {
	n.pushes.Broadcast(Told{To: to, Delivery: event, Untold: match})
}

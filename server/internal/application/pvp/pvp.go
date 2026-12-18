// Package pvp is the pvp module's facade: the queue, offers, ratings, the board and arena builds; its types and kernel errors are the module's contract.
package pvp

import (
	"context"
	"log/slog"
	"math/rand/v2"

	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/pkg/facade"
	"finga/pkg/hub"
	"finga/pkg/panics"
	"finga/pkg/runner"
)

// pushQueue bounds a node's stream of pvp pushes.
const pushQueue = 4096

// Module is the pvp module; every call to it goes through these methods.
type Module struct {
	calls  *facade.Calls
	svc    *cases
	pushes *hub.Hub[Told]
}

// Deps are what the module is built from.
type Deps struct {
	Calls      *facade.Calls    // traces, counts and times its facade calls
	Logger     *slog.Logger     // its lines, tagged with the module
	Panics     *panics.Recorder // its recovered panics
	Tasks      runner.Tasks     // where it adds its background jobs
	Data       *gamedata.Data
	World      WorldFeed
	Social     SocialFeed
	Characters Characters
	Items      Items // ranks' pieces go to the wardrobe
	Store      Store // its persistence, which the wiring builds on the process's database
	Push       Push  // what it tells a player, as the message the connection sends
}

// New builds the module and adds its matcher and its follower of the world's outcomes; the queue lives in memory, so a restart empties it.
func New(d Deps) (*Module, error) {
	pushes := hub.New[Told](pushQueue)
	world, social := d.World, d.Social
	svc := newCases(casesDeps{
		Data:       d.Data,
		World:      world,
		Social:     social,
		Characters: d.Characters,
		Store:      d.Store,
		Items:      d.Items,
		Notifier:   notifier{pushes},
		Push:       d.Push,
		Logger:     d.Logger,
		Panics:     d.Panics,
		Rand: rand.New(
			rand.NewPCG(rand.Uint64(), rand.Uint64()),
		), //nolint:gosec // bots' classes and names, not a secret
	})
	d.Tasks.Task("matcher", svc.Run, runner.Restartable)
	d.Tasks.Task("parties", func(ctx context.Context) error {
		social.FollowParties(ctx, svc.PartyChanged, svc.Resync)
		return nil
	}, runner.Restartable)
	d.Tasks.Task(
		"outcomes",
		func(ctx context.Context) error { return svc.Outcomes(ctx, world.FollowResults) },
		runner.Restartable,
	)
	return &Module{calls: d.Calls, svc: svc, pushes: pushes}, nil
}

// Queue puts the character in a mode's queue.
func (m *Module) Queue(ctx context.Context, p Player, mode string) (err error) {
	ctx, call := m.calls.Start(ctx, "Queue")
	defer call.End(&err)
	return m.svc.Queue(ctx, p, mode)
}

// LeaveQueue takes the character out of the queue, declining an offer standing.
func (m *Module) LeaveQueue(ctx context.Context, who kernel.CharacterID) (err error) {
	ctx, call := m.calls.Start(ctx, "LeaveQueue")
	defer call.End(&err)
	return m.svc.Leave(ctx, who)
}

// Answer accepts or declines an offer.
func (m *Module) Answer(ctx context.Context, who kernel.CharacterID, offer string, accept bool) (err error) {
	ctx, call := m.calls.Start(ctx, "Answer")
	defer call.End(&err)
	return m.svc.Answer(ctx, who, offer, accept)
}

// Offline takes a character who went offline out of the queue.
func (m *Module) Offline(ctx context.Context, who kernel.CharacterID) (err error) {
	ctx, call := m.calls.Start(ctx, "Offline")
	defer call.End(&err)
	m.svc.Offline(ctx, who)
	return nil
}

// SetBuild saves the arena build of one of the account's characters, which their match, if they're in one, fights with from its next round.
func (m *Module) SetBuild(
	ctx context.Context,
	account kernel.AccountID,
	id kernel.CharacterID,
	bar []string,
	traits map[string]string,
) (err error) {
	ctx, call := m.calls.Start(ctx, "SetBuild")
	defer call.End(&err)
	return m.svc.SetBuild(ctx, account, id, bar, traits)
}

// Profile is one of the account's characters' standing in each rated mode, and their arena build.
func (m *Module) Profile(ctx context.Context, account kernel.AccountID, id kernel.CharacterID) (_ Profile, err error) {
	ctx, call := m.calls.Start(ctx, "Profile")
	defer call.End(&err)
	return m.svc.Profile(ctx, account, id)
}

// Leaderboard is a rated mode's top placed characters, highest first.
func (m *Module) Leaderboard(ctx context.Context, mode string) (_ []Row, err error) {
	ctx, call := m.calls.Start(ctx, "Leaderboard")
	defer call.End(&err)
	return m.svc.Leaderboard(ctx, mode)
}

// Missed is what the character missed while away, for their Welcome: the newest matches that ended without them, and the older ones it counts.
func (m *Module) Missed(ctx context.Context, id kernel.CharacterID) (_ Missed, err error) {
	ctx, call := m.calls.Start(ctx, "Missed")
	defer call.End(&err)
	return m.svc.Missed(ctx, id)
}

// Told marks the character told of matches' outcomes, which a node handed them.
func (m *Module) Told(ctx context.Context, id kernel.CharacterID, matches []kernel.MatchID) (err error) {
	ctx, call := m.calls.Start(ctx, "Told")
	defer call.End(&err)
	return m.svc.Told(ctx, id, matches)
}

// Subscribe opens a node's pushes from now on: every player's, which the server hands to those it has.
func (m *Module) Subscribe(node string) *hub.Sub[Told] {
	return m.pushes.Subscribe(node)
}

// notifier sends each push to every node; it never blocks.
type notifier struct{ pushes *hub.Hub[Told] }

// Tell sends msg for to.
func (n notifier) Tell(to kernel.CharacterID, msg any) {
	n.pushes.Broadcast(Told{To: to, Delivery: msg})
}

// TellAway sends msg for to, of a match that ended while they were away.
func (n notifier) TellAway(to kernel.CharacterID, msg any, match kernel.MatchID) {
	n.pushes.Broadcast(Told{To: to, Delivery: msg, Untold: match})
}

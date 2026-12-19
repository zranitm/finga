// Package pvp is the pvp module's facade: the queue, offers, ratings, the board and arena builds; its types and kernel errors are the module's contract.
package pvp

import (
	"context"
	"math/rand/v2"

	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/process"
	"finga/pkg/hub"
	"finga/pkg/runner"
)

// pushQueue bounds a node's stream of pvp pushes.
const pushQueue = 4096

// Module is the pvp module; every call to it goes through these methods.
type Module struct {
	svc    *cases
	pushes *hub.Hub[Told]
}

// Ports are the other modules as the pvp module calls them.
type Ports struct {
	World      WorldFeed
	Social     SocialFeed
	Characters Characters
	Items      Items // ranks' pieces go to the wardrobe
}

// moduleName is the module as its logs, panics and tasks name it.
const moduleName = "pvp"

// New builds the module and adds its matcher and its follower of the world's outcomes; the queue lives in memory, so a restart empties it.
func New(p *process.Process, data *gamedata.Data, store Store, push Push, ports Ports) (*Module, error) {
	log := p.Logger(moduleName)
	rec, err := p.Recorder(moduleName)
	if err != nil {
		return nil, err
	}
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
		Push:       push,
		Logger:     log,
		Panics:     rec,
		Rand: rand.New(
			rand.NewPCG(rand.Uint64(), rand.Uint64()),
		), //nolint:gosec // bots' classes and names, not a secret
	})
	p.Task(moduleName, rec, "matcher", svc.Run, runner.Restartable)
	p.Task(moduleName, rec, "parties", func(ctx context.Context) error {
		social.FollowParties(ctx, svc.PartyChanged, svc.Resync)
		return nil
	}, runner.Restartable)
	p.Task(moduleName, rec,
		"outcomes",
		func(ctx context.Context) error { return svc.Outcomes(ctx, world.FollowResults) },
		runner.Restartable,
	)
	return &Module{svc: svc, pushes: pushes}, nil
}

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
func (m *Module) Offline(ctx context.Context, who kernel.CharacterID) error {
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

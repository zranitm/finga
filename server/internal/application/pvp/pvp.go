// Package pvp is the pvp module's facade: the queue, offers, ratings, the board and arena builds; its types and kernel errors are the module's contract.
package pvp

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"sync"

	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/pkg/hub"
	"finga/pkg/panics"
)

// pushQueue bounds the stream of pvp pushes.
const pushQueue = 4096

// Module is the pvp module: the queue, its tickets, the offers made from them and the matcher that makes them, over the other modules and its store; one mutex orders every change with what it tells. Every call to it goes through these methods.
type Module struct {
	data       *gamedata.Data
	world      WorldFeed
	social     Social
	characters Characters
	store      Store
	items      Items
	log        *slog.Logger
	panics     *panics.Recorder
	rand       *rand.Rand // picks bots: their class, name and build
	pushes     *hub.Hub[Told]
	rules      gamedata.PvpRules

	mu      sync.Mutex
	tickets map[kernel.CharacterID]*ticket // by each member
	offers  map[string]*offer
	opening map[kernel.CharacterID]bool // accepted, while the world opens their match
	// openingBots are the bots of the matches the world is opening; room is how many more bots a step may offer.
	openingBots, room int
	boards            boards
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
	return newModule(
		log,
		rec,
		data,
		store,
		ports,
		rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())), //nolint:gosec // bots' classes and names, not a secret
	)
}

// newModule is the module over its ports, picking bots from rng.
func newModule(
	log *slog.Logger,
	rec *panics.Recorder,
	data *gamedata.Data,
	store Store,
	ports Ports,
	rng *rand.Rand,
) *Module {
	return &Module{
		data:       data,
		world:      ports.World,
		social:     ports.Social,
		characters: ports.Characters,
		store:      store,
		items:      ports.Items,
		log:        log,
		panics:     rec,
		rand:       rng,
		pushes:     hub.New[Told](pushQueue),
		rules:      data.Pvp(),
		tickets:    map[kernel.CharacterID]*ticket{},
		offers:     map[string]*offer{},
		opening:    map[kernel.CharacterID]bool{},
		boards:     boards{read: map[string]board{}},
	}
}

// FollowParties follows social's parties until ctx ends, keeping the queued parties as they change.
func (s *Module) FollowParties(ctx context.Context) error {
	s.social.FollowParties(ctx, s.partyChanged, s.resync)
	return nil
}

// FollowResults hands record each of the world's match results until ctx ends.
func (s *Module) FollowResults(ctx context.Context, record func(Result)) error {
	return s.world.FollowResults(ctx, record)
}

// Subscribe opens the pushes from now on: every player's, which the server hands to those it has; a newer one closes the older, as a full queue does.
func (s *Module) Subscribe() *hub.Sub[Told] {
	return s.pushes.Subscribe(hub.Sole)
}

// push sends event for to; it never blocks.
func (s *Module) push(to kernel.CharacterID, event Delivery) {
	s.pushes.Broadcast(Told{To: to, Delivery: event})
}

// pushAway sends event for to, of a match that ended while they were away.
func (s *Module) pushAway(to kernel.CharacterID, event Delivery, match kernel.MatchID) {
	s.pushes.Broadcast(Told{To: to, Delivery: event, Untold: match})
}

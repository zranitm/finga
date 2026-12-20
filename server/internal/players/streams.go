package players

import (
	"context"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/errgroup"

	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/internal/push"
	"finga/pkg/panics"
)

// Each Follow call resubscribes after a break until ctx ends.

// StreamsWorld is the world module's stream of deliveries for its players.
type StreamsWorld interface {
	FollowDeliveries(ctx context.Context, deliver func(model.WorldEvent))
}

// StreamsSessions checks that a login session still holds; the minute check asks it.
type StreamsSessions interface {
	Check(ctx context.Context, sessionID kernel.SessionID) error
}

// StreamsDeps are what the push flow is built from.
type StreamsDeps struct {
	Sessions StreamsSessions
	Registry *Connections // the sessions both flows share
	World    StreamsWorld
	Logger   *slog.Logger
	Panics   *panics.Recorder     // a round's call for one player, which runs on its own goroutine
	Traces   trace.TracerProvider // each background round's trace, never kept: it joins the round's log lines and calls
}

// StreamsOptions tune the push flow.
type StreamsOptions struct {
	SessionCheckInterval time.Duration // how often every session is checked with StreamsSessions
}

// Streams runs the push flow over the registry's sessions.
type Streams struct {
	deps     StreamsDeps
	opts     StreamsOptions
	tracer   trace.Tracer
	sessions *Connections
	cache    *push.Cache // what the deliveries of one map event share
}

// NewStreams builds the push flow over deps.
func NewStreams(deps StreamsDeps, opts StreamsOptions) *Streams {
	return &Streams{
		deps:     deps,
		opts:     opts,
		tracer:   deps.Traces.Tracer(streamsTracer),
		sessions: deps.Registry,
		cache:    push.NewCache(),
	}
}

const streamsTracer = "finga/internal/players/streams"

// Run follows the modules' streams and periodically checks the sessions, until ctx is done or one of them panics.
func (g *Streams) Run(ctx context.Context) error {
	group, gctx := errgroup.WithContext(ctx)
	start := func(f func(ctx context.Context)) {
		group.Go(func() (err error) {
			defer panics.Capture(&err)
			f(gctx)
			return nil
		})
	}
	start(func(ctx context.Context) { g.deps.World.FollowDeliveries(ctx, g.worldDelivered) })
	start(g.checkSessionsEvery)
	return group.Wait()
}

package players

import (
	"context"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/errgroup"

	"finga/internal/model/kernel"
	"finga/pkg/panics"
)

// StreamsSessions checks that a login session still holds; the minute check asks it.
type StreamsSessions interface {
	Check(ctx context.Context, sessionID kernel.SessionID) error
}

// StreamsDeps are what the push flow is built from.
type StreamsDeps struct {
	Sessions StreamsSessions
	Registry *Connections // the sessions both flows share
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
}

// NewStreams builds the push flow over deps.
func NewStreams(deps StreamsDeps, opts StreamsOptions) *Streams {
	return &Streams{
		deps:     deps,
		opts:     opts,
		tracer:   deps.Traces.Tracer(streamsTracer),
		sessions: deps.Registry,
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
	start(g.checkSessionsEvery)
	return group.Wait()
}

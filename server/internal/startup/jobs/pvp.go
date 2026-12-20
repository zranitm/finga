package jobs

import (
	"context"
	"time"

	"finga/internal/application/pvp"
	"finga/internal/startup/process"
	"finga/pkg/panics"

	"golang.org/x/sync/errgroup"
)

const (
	// matchEvery is how often the matcher lapses the offers and matches the queue.
	matchEvery = time.Second
	// storesAtOnce is how many results are stored at once; more wait, and the world's queue holds the rest.
	storesAtOnce = 16
)

// addPvp adds the pvp module's jobs: its matcher, and its follows of social's parties and of the world's match results.
func addPvp(p *process.Process, m *pvp.Module) {
	const module = "pvp"
	rec := p.Recorder(module)
	p.Task(
		module,
		"matcher",
		func(ctx context.Context) error { return matchEach(ctx, matchEvery, m.Match) },
		process.Restartable,
	)
	p.Task(module, "party follow", m.FollowParties, process.Restartable)
	p.Task(module, "match results", func(ctx context.Context) error {
		return recordEach(ctx, rec, m.FollowResults, m.Record)
	}, process.Restartable)
}

// matchEach calls match every d until ctx ends.
func matchEach(ctx context.Context, d time.Duration, match func(now time.Time)) error {
	tick := time.NewTicker(d)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case now := <-tick.C:
			match(now)
		}
	}
}

// recordEach stores each result follow hands it on its own goroutine, storesAtOnce at most, so one slow store holds up no other match's; it waits for those under way before it returns.
func recordEach(
	ctx context.Context,
	rec *panics.Recorder,
	follow func(ctx context.Context, record func(pvp.Result)) error,
	record func(ctx context.Context, r pvp.Result),
) error {
	var stores errgroup.Group
	stores.SetLimit(storesAtOnce)
	err := follow(ctx, func(r pvp.Result) {
		stores.Go(func() error {
			rec.Do(ctx, panics.FlowJob, func() { record(ctx, r) }, "job", "record_match", "match_id", r.Match)
			return nil
		})
	})
	_ = stores.Wait()
	return err
}

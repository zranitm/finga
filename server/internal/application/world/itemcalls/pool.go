// Package itemcalls runs the world's calls to the item module off the ticks, on a pool of workers.
package itemcalls

import (
	"context"
	"fmt"

	"golang.org/x/sync/errgroup"

	"finga/pkg/observability/metrics"
	"finga/pkg/panics"
)

// Observer counts the calls queued or running.
type Observer interface {
	CallQueued()
	CallDone()
}

// call is a job and what settles its caller if the job panics.
type call struct {
	name    string // the operation its database transactions are counted under
	run     func(ctx context.Context)
	onPanic func(ctx context.Context, err error)
}

// Pool runs the calls to the item module, so a tick never waits on the database.
type Pool struct {
	jobs   chan call
	n      int
	obs    Observer
	panics *panics.Recorder
}

// queue is how many calls may wait for a worker.
const queue = 1024

// Deps are what the pool reports to; all are required.
type Deps struct {
	Observer Observer
	Panics   *panics.Recorder // a job's panic
}

// Options size the pool.
type Options struct {
	Workers int // calls that run at once
}

// NewPool makes the pool, which Run starts.
func NewPool(d Deps, o Options) *Pool {
	return &Pool{jobs: make(chan call, queue), n: o.Workers, obs: d.Observer, panics: d.Panics}
}

// Submit queues the call name, whose database transactions are counted under that operation; false when the queue is full. A job answers whoever waits on it by posting its result to them, and a job that panics never does: onPanic then settles them with err, as the job would have with a failure of its own, so the counters and holds a caller keeps for its call come down. A job nobody waits on passes a func that does nothing.
func (w *Pool) Submit(name string, job func(ctx context.Context), onPanic func(ctx context.Context, err error)) bool {
	select {
	case w.jobs <- call{name: name, run: job, onPanic: onPanic}:
		w.obs.CallQueued()
		return true
	default:
		return false
	}
}

// Run serves calls until ctx is done; a call's panic is recorded, and one outside a call stops the pool and is returned.
func (w *Pool) Run(ctx context.Context) error {
	g, gctx := errgroup.WithContext(ctx)
	for range w.n {
		g.Go(func() (err error) {
			defer panics.Capture(&err)
			for {
				select {
				case <-gctx.Done():
					return nil
				case c := <-w.jobs:
					w.do(gctx, c)
					w.obs.CallDone()
				}
			}
		})
	}
	return g.Wait()
}

// do runs a call; its panic is recorded, and its caller settled with it.
func (w *Pool) do(ctx context.Context, c call) {
	defer func() {
		if p := recover(); p != nil {
			e := panics.Of(p)
			w.panics.Record(ctx, panics.FlowJob, e, "job", "item_call")
			w.panics.Do(
				ctx,
				panics.FlowJob,
				func() { c.onPanic(ctx, fmt.Errorf("the item call failed: %w", e)) },
				"job",
				"item_call_settle",
			)
		}
	}()
	c.run(metrics.WithOperation(ctx, c.name))
}

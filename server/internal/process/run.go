// Package runner runs listeners and tasks; shutdown drops readiness, runs Drain, stops the listeners, then the tasks.
// Every goroutine the game starts runs here or under a panics.Recorder, so no panic goes unrecovered.
package process

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"finga/pkg/observability/metrics"
	"finga/pkg/panics"
	"finga/pkg/retry"
)

// Server is what a listener serves.
type Server interface {
	// Serve accepts on ln until Shutdown; it returns nil once shut down.
	Serve(ln net.Listener) error
	// Shutdown stops accepting and waits for in-flight work until ctx ends, then stops the rest.
	Shutdown(ctx context.Context) error
}

// Listener is one address and what it serves.
type Listener struct {
	Name   string
	Addr   string // host:port; port 0 picks a free one
	Server Server
}

// Kind is what a task's failure does: a panic, an error, or an end before shutdown.
type Kind int

const (
	// Vital tasks own live game state no restart brings back; a failure shuts the process down.
	Vital Kind = iota + 1
	// Restartable tasks keep no live state of their own; a failure restarts the task with backoff.
	Restartable
)

// Task is a background job that runs until the process stops.
type Task struct {
	Name   string
	Module string // whose task it is, in its logs and restart count; empty for none
	Kind   Kind   // no default: every task says which it is
	Run    func(ctx context.Context) error
	// Panics records the task's panics; nil uses the process's.
	Panics *panics.Recorder
}

// A restartable task waits restartFirst before its first restart, twice as long before each next, up to restartMax.
const (
	restartFirst = 100 * time.Millisecond
	restartMax   = 5 * time.Second
)

// Ready reports whether the process can take traffic now.
func (p *Process) Ready() bool { return p.ready.Load() }

// fatalFunc stops the process for err; failed says err is a failure, not a vital task merely ending, which a failure's own report outranks.
type fatalFunc func(err error, failed bool)

// runTasks runs the tasks until ctx ends; a vital task's failure is fatal, lest the process stay ready, and a restartable one's restarts it.
func (p *Process) runTasks(ctx context.Context, fatal fatalFunc) {
	var wg sync.WaitGroup
	for _, t := range p.tasks {
		wg.Go(func() {
			if t.Kind == Restartable {
				p.keep(ctx, t, fatal)
				return
			}
			if err := p.run(ctx, t); ctx.Err() == nil || isPanic(err) {
				fatal(fmt.Errorf("task %s: %w", t.Name, early(ctx, err)), err != nil)
			}
		})
	}
	wg.Wait()
}

// keep runs t again after each failure before shutdown, waiting longer after each failure in a row; a run past restartMax starts the wait over.
func (p *Process) keep(ctx context.Context, t Task, fatal fatalFunc) {
	wait := retry.Backoff(restartFirst, restartMax)
	for {
		began := time.Now()
		err := p.run(ctx, t)
		if ctx.Err() != nil {
			if isPanic(err) {
				fatal(fmt.Errorf("task %s: %w", t.Name, err), true)
			}
			return
		}
		retry.AfterRun(wait, time.Since(began))
		pause := wait.NextBackOff()
		p.log.ErrorContext(
			ctx,
			"task failed; restarting",
			append(t.attrs(), "err", early(ctx, err), "after", pause)...)
		if !retry.Sleep(ctx, pause) {
			return
		}
		if p.restarts != nil { // counted as it restarts, so a shutdown during the wait counts none
			p.restarts.Inc(t.Module, t.Name)
		}
	}
}

// run runs t once; a panic is recorded and returned, and an error after shutdown began is logged.
func (p *Process) run(ctx context.Context, t Task) error {
	err := capture(ctx, t)
	switch e, ok := errors.AsType[*panics.Error](err); {
	case ok:
		rec := t.Panics
		if rec == nil {
			rec = p.panics
		}
		rec.Record(ctx, panics.FlowTask, e, append(t.attrs(), "err", err.Error())...)
	case err != nil && ctx.Err() != nil:
		p.log.ErrorContext(ctx, "task stopped with an error", append(t.attrs(), "err", err)...)
	}
	return err
}

func (t Task) attrs() []any {
	if t.Module == "" {
		return []any{"task", t.Name}
	}
	return []any{"module", t.Module, "task", t.Name}
}

func isPanic(err error) bool {
	_, ok := errors.AsType[*panics.Error](err)
	return ok
}

// early is a task's end before shutdown as an error, err or errTaskEnded; a panic stays as it is.
func early(ctx context.Context, err error) error {
	if isPanic(err) || ctx.Err() != nil {
		return err
	}
	return errors.Join(errTaskEnded, err)
}

var errTaskEnded = errors.New("stopped before shutdown")

func capture(ctx context.Context, t Task) (err error) {
	defer panics.Capture(&err)
	return t.Run(ctx)
}

// drainShare is the part of the grace Drain may take, one in drainShare, so a slow drain never cuts the listeners' requests in flight.
const drainShare = 2

// opsListener is the ops endpoints' listener, as the logs name it.
const opsListener = "ops"

// Run serves until ctx ends, then shuts down gracefully: it binds all listeners or none, serves until ctx ends or a listener fails, then drops readiness, runs the drain steps, stops the listeners and then the tasks.
func (p *Process) Run(ctx context.Context) error {
	for _, t := range p.tasks {
		if t.Kind != Vital && t.Kind != Restartable {
			return fmt.Errorf("task %s: no kind: vital or restartable", t.Name)
		}
	}
	listeners := p.servers()
	lns, err := bind(listeners)
	if err != nil {
		return err
	}
	runCtx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	var (
		mu       sync.Mutex
		fatalErr error // read after tasks.Wait
		weak     bool  // fatalErr says only that a vital task ended, which a failure reported after it explains
	)
	fatal := func(err error, failed bool) {
		mu.Lock()
		if fatalErr == nil || weak && failed {
			fatalErr, weak = err, !failed
		}
		mu.Unlock()
		stop(err)
	}
	taskCtx, stopTasks := context.WithCancel(context.WithoutCancel(ctx))
	var tasks sync.WaitGroup
	tasks.Go(func() { p.runTasks(taskCtx, fatal) })

	serving, servingCtx := errgroup.WithContext(runCtx)
	for i, ln := range lns {
		l := listeners[i]
		serving.Go(func() error {
			if err := l.Server.Serve(ln); err != nil {
				return fmt.Errorf("%s: %w", l.Name, err)
			}
			return nil
		})
	}
	p.ready.Store(true)
	for i, l := range listeners {
		p.log.InfoContext(ctx, "listening", "listener", l.Name, "addr", lns[i].Addr().String())
	}

	<-servingCtx.Done()
	failed := runCtx.Err() == nil // the serving context ended on its own: a listener failed
	p.ready.Store(false)
	p.log.InfoContext(ctx, "shutting down", "grace", p.cfg.ShutdownGrace)
	graceCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), p.cfg.ShutdownGrace)
	defer cancel()
	if !failed {
		drainCtx, drained := context.WithTimeout(graceCtx, p.cfg.ShutdownGrace/drainShare)
		p.drain(drainCtx)
		drained()
	}
	var shutdown errgroup.Group
	for _, l := range listeners {
		shutdown.Go(func() error {
			if err := l.Server.Shutdown(graceCtx); err != nil {
				return fmt.Errorf("%s: %w", l.Name, err)
			}
			return nil
		})
	}
	shutdownErr := shutdown.Wait()
	servingErr := serving.Wait()
	stopTasks()
	tasks.Wait()
	if fatalErr != nil {
		return fatalErr
	}
	if servingErr != nil {
		return servingErr
	}
	return shutdownErr
}

// servers are the listeners the process serves: those added, then the ops endpoints on cfg.Ops.Addr when it is set; each HTTP server's own errors go to the process's logger.
func (p *Process) servers() []Listener {
	listeners := slices.Clone(p.listeners)
	if p.cfg.Ops.Addr != "" {
		listeners = append(
			listeners,
			Listener{
				Name:   opsListener,
				Addr:   p.cfg.Ops.Addr,
				Server: HTTP(Probes(p.Ready, metrics.Handler(p.registry))),
			},
		)
	}
	for _, l := range listeners {
		if s, ok := l.Server.(*httpServer); ok && s.srv.ErrorLog == nil {
			s.srv.ErrorLog = slog.NewLogLogger(
				p.log.Handler(),
				slog.LevelError,
			) // a panic no handler recovered, among others
		}
	}
	return listeners
}

// drain runs the modules' steps, in the order they were added.
func (p *Process) drain(ctx context.Context) {
	for _, d := range p.drains {
		d(ctx)
	}
}

func bind(listeners []Listener) ([]net.Listener, error) {
	lns := make([]net.Listener, 0, len(listeners))
	for _, l := range listeners {
		ln, err := net.Listen("tcp", l.Addr)
		if err != nil {
			for _, open := range lns {
				_ = open.Close()
			}
			return nil, fmt.Errorf("%s: %w", l.Name, err)
		}
		lns = append(lns, ln)
	}
	return lns, nil
}

// No whole-request read or write timeout: either would end a WebSocket; a handler sets its own deadlines.
const (
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 2 * time.Minute // a kept-alive connection between requests
)

// HTTP serves h.
func HTTP(h http.Handler) Server {
	return &httpServer{srv: &http.Server{Handler: h, ReadHeaderTimeout: readHeaderTimeout, IdleTimeout: idleTimeout}}
}

type httpServer struct{ srv *http.Server }

// Serve serves HTTP on ln until Shutdown.
func (s *httpServer) Serve(ln net.Listener) error {
	if err := s.srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Shutdown waits for in-flight requests until ctx ends, then closes the rest.
func (s *httpServer) Shutdown(ctx context.Context) error {
	if err := s.srv.Shutdown(ctx); err != nil {
		_ = s.srv.Close()
		return err
	}
	return nil
}

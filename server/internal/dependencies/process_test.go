package dependencies

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"finga/config"
	"finga/pkg/facade"
	"finga/pkg/module"
	"finga/pkg/observability/metrics"
	"finga/pkg/observability/metrics/promtest"
	"finga/pkg/observability/tracing"
	"finga/pkg/panics"
	"finga/pkg/runner"
	"finga/pkg/runner/runnertest"
)

// testProcess is a process over a loopback ops listener, logging to log into registry.
func testProcess(t *testing.T, tracing tracing.Config, log *slog.Logger, registry *prometheus.Registry) *process {
	t.Helper()
	p, err := newProcess(
		config.Config{Ops: config.OpsSection{Addr: "127.0.0.1:0"}, ShutdownGrace: time.Second, Tracing: tracing},
		log,
		registry,
	)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// shopModule is the process's part named name.
func shopModule(t *testing.T, p *process, name string) *module.Handle {
	t.Helper()
	m, err := p.module(name, rules)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// newPublic is a process that serves players over HTTP, as the game does.
func newPublic(t *testing.T, log *runnertest.Log) *process {
	t.Helper()
	p := testProcess(t, tracing.Config{FlushTimeout: time.Second}, log.Logger(), metrics.NewRegistry())
	p.addListener("http", "127.0.0.1:0", http.NotFoundHandler())
	return p
}

// errInternal is the test game's error for a panicking call, which rules gives the calls.
var (
	errInternal = errors.New("internal error")
	rules       = facade.Rules{
		ReasonOf: func(error) (string, bool) { return "", false },
		Internal: errInternal,
	}
)

// A process runs its modules' tasks and serves its ops endpoints until it stops, then releases what it opened, last first.
func TestAProcessRunsItsTasksAndClosesWhatItOpened(t *testing.T) {
	ran := make(chan struct{})
	var closed []string
	log := runnertest.NewLog()
	h := testProcess(t, tracing.Config{FlushTimeout: time.Second}, log.Logger(), metrics.NewRegistry())
	shopModule(
		t,
		h,
		"shop",
	).Task("worker", func(ctx context.Context) error { close(ran); <-ctx.Done(); return nil }, runner.Vital)
	h.onClose(func() { closed = append(closed, "pool") })
	h.onClose(func() { closed = append(closed, "cache") })

	p := runnertest.Start(t, log, h.run, "ops")
	opsAddr := p.Addr("ops")
	<-ran
	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		t.Run("ops "+path, func(t *testing.T) {
			status, body := runnertest.Get(t, "http://"+opsAddr+path)
			if status != http.StatusOK || (path == "/metrics" && !strings.Contains(body, "go_goroutines")) {
				t.Fatalf("%s: %d %s", path, status, body)
			}
		})
	}

	if err := p.Stop(); err != nil {
		t.Fatal(err)
	}
	h.close()
	if want := []string{"cache", "pool"}; !slices.Equal(closed, want) {
		t.Fatalf("Close released %v; want %v", closed, want)
	}
	if res, err := http.Get("http://" + opsAddr + "/readyz"); err == nil {
		res.Body.Close()
		t.Fatal("ops still answers after shutdown")
	}
}

func TestAProcessServesItsHTTPListenerAndOps(t *testing.T) {
	log := runnertest.NewLog()
	h := newPublic(t, log)
	shopModule(t, h, "edge")
	p := runnertest.Start(t, log, h.run, "http", "ops")
	// Readiness checks no dependency, so a shared outage cannot pull every instance out of rotation at once.
	for _, path := range []string{"/readyz", "/healthz"} {
		if status, body := runnertest.Get(
			t,
			"http://"+p.Addr("ops")+path,
		); status != http.StatusOK ||
			(path == "/readyz" && !strings.Contains(body, "ready")) {
			t.Errorf("ops %s: status %d body %s", path, status, body)
		}
	}
	// Players reach only the public listener, so the probes and the metrics are not on it.
	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		if status, _ := runnertest.Get(t, "http://"+p.Addr("http")+path); status != http.StatusNotFound {
			t.Errorf("the public listener answered %s with %d", path, status)
		}
	}
	if status, body := runnertest.Get(
		t,
		"http://"+p.Addr("ops")+"/metrics",
	); status != http.StatusOK ||
		!strings.Contains(body, "finga_panics_total") {
		t.Errorf("ops /metrics: status %d, the panic counter missing", status)
	}
	if err := p.Stop(); err != nil {
		t.Fatal(err)
	}
	if res, err := http.Get("http://" + p.Addr("ops") + "/healthz"); err == nil {
		res.Body.Close()
		t.Fatal("the listener still answers after shutdown")
	}
}

// A drain step runs after readiness turns 503, so the load balancer stops sending new connections first.
func TestADrainStepRunsAfterReadinessTurnsOff(t *testing.T) {
	log := runnertest.NewLog()
	h := newPublic(t, log)
	var addr string // set before the drain runs
	drained := make(chan int, 1)
	h.onDrain(func(context.Context) {
		res, err := http.Get("http://" + addr + "/readyz") // the listener still serves while draining
		if err != nil {
			drained <- 0
			return
		}
		res.Body.Close()
		drained <- res.StatusCode
	})
	p := runnertest.Start(t, log, h.run, "http", "ops")
	addr = p.Addr("ops")
	if err := p.Stop(); err != nil {
		t.Fatal(err)
	}
	if code := <-drained; code != http.StatusServiceUnavailable {
		t.Fatalf("readyz answered %d while draining, want 503", code)
	}
}

// The host's tracer provider samples every module's entry points, and Close flushes and ends it.
func TestTheHostTracesItsEntryPointsUntilClose(t *testing.T) {
	h := testProcess(t, tracing.Config{FlushTimeout: time.Second}, runnertest.NewLog().Logger(), metrics.NewRegistry())
	shopModule(t, h, "shop").TraceRoots(func(name string) bool { return name == "shop.buy" })
	shopModule(t, h, "edge").TraceRoots(func(name string) bool { return name == "edge.enter" })
	_, enter := h.traces.Tracer("test").Start(context.Background(), "edge.enter")
	if !enter.IsRecording() {
		t.Fatal("a second module's entry point is not sampled")
	}
	enter.End()
	tracer := h.traces.Tracer("test")
	_, buy := tracer.Start(context.Background(), "shop.buy")
	_, tick := tracer.Start(context.Background(), "shop.tick")
	if !buy.IsRecording() || tick.IsRecording() || !tick.SpanContext().TraceID().IsValid() {
		t.Fatalf(
			"an entry point recording %v, another root recording %v with IDs %v",
			buy.IsRecording(),
			tick.IsRecording(),
			tick.SpanContext(),
		)
	}
	buy.End()
	tick.End()
	h.close()
	if _, after := h.traces.Tracer("test").Start(context.Background(), "shop.buy"); after.IsRecording() {
		t.Fatal("still recording after Close")
	}
}

// Compose stops a service shutdown_grace plus 5 s after asking; the last flush must leave room in that margin.
func TestCloseGivesUpOnASilentCollectorWithinTwoSeconds(t *testing.T) {
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	go func() {
		for {
			c, err := silent.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	h := testProcess(
		t,
		tracing.Config{OTLPEndpoint: silent.Addr().String(), FlushTimeout: 2 * time.Second},
		runnertest.NewLog().Logger(),
		metrics.NewRegistry(),
	)
	shopModule(t, h, "shop").TraceRoots(func(name string) bool { return name == "shop.buy" })
	_, buy := h.traces.Tracer("test").Start(context.Background(), "shop.buy")
	buy.End()
	start := time.Now()
	h.close()
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("Close took %v with a silent collector", took)
	}
}

// Modules share the process: one registry, each one's panics and restarts counted under its name.
func TestModulesShareTheProcessAndCountUnderTheirNames(t *testing.T) {
	var logs lockedBuffer
	reg := metrics.NewRegistry()
	h := testProcess(t, tracing.Config{FlushTimeout: time.Second}, slog.New(slog.NewJSONHandler(&logs, nil)), reg)
	shop, edge := shopModule(t, h, "shop"), shopModule(t, h, "edge")
	restarted := make(chan struct{})
	var runs atomic.Int32
	shop.Task("restock", func(ctx context.Context) error {
		if runs.Add(1) == 1 {
			panic("empty shelf")
		}
		close(restarted)
		<-ctx.Done()
		return nil
	}, runner.Restartable)
	edge.Task("door", func(ctx context.Context) error { <-ctx.Done(); return nil }, runner.Restartable)
	edge.Panics.Do(context.Background(), panics.FlowHTTP, func() { panic("bad request") })
	sell := func(ctx context.Context) (err error) {
		_, call := shop.Calls.Start(ctx, "Sell")
		defer call.End(&err)
		panic("till jammed")
	}
	if err := sell(context.Background()); !errors.Is(err, errInternal) {
		t.Fatalf("a panicking call returned %v", err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- h.run(ctx) }()
	<-restarted
	for _, tt := range []struct {
		metric string
		labels []string
		want   float64
	}{
		{"finga_panics_total", []string{"module", "shop", "flow", "task"}, 1},
		{"finga_panics_total", []string{"module", "edge", "flow", "http"}, 1},
		{"finga_panics_total", []string{"module", "edge", "flow", "task"}, 0},
		{"finga_panics_total", []string{"module", "shop", "flow", "call"}, 1},
		{"finga_module_calls_total", []string{"module", "shop", "method", "Sell", "code", "internal"}, 1},
		{"finga_task_restarts_total", []string{"module", "shop", "task", "restock"}, 1},
		{"finga_task_restarts_total", []string{"module", "edge", "task", "door"}, 0},
	} {
		if got := promtest.Sample(t, reg, tt.metric, tt.labels...); got != tt.want {
			t.Errorf("%s%v = %v, want %v", tt.metric, tt.labels, got, tt.want)
		}
	}
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), `"module":"shop","flow":"task","panic":"empty shelf"`) {
		t.Fatalf("the restock panic was not logged under its module: %s", logs.String())
	}
}

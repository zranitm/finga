package process_test

import (
	"bytes"
	"context"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"finga/config"
	"finga/internal/startup/process"
	"finga/internal/startup/process/processtest"
	"finga/pkg/observability/metrics"
	"finga/pkg/observability/metrics/promtest"
	"finga/pkg/observability/tracing"
	"finga/pkg/panics"
)

// testProcess is a process over a loopback ops listener, logging to log into registry.
func testProcess(
	t *testing.T,
	tracing tracing.Config,
	log *slog.Logger,
	registry *prometheus.Registry,
) *process.Process {
	t.Helper()
	p, err := process.New(
		config.Config{Ops: config.OpsSection{Addr: "127.0.0.1:0"}, ShutdownGrace: time.Second, Tracing: tracing},
		log,
		registry,
		"test",
	)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// recorder is the module's panic recorder, which a module asks the process for as it is built.
func recorder(t *testing.T, p *process.Process, module string) *panics.Recorder {
	t.Helper()
	return p.Recorder(module)
}

// newPublic is a process that serves players over HTTP, as the game does.
func newPublic(t *testing.T, log *processtest.Log) *process.Process {
	t.Helper()
	p := testProcess(t, tracing.Config{FlushTimeout: time.Second}, log.Logger(), metrics.NewRegistry())
	p.AddListener("http", "127.0.0.1:0", http.NotFoundHandler())
	return p
}

// A process runs its modules' tasks and serves its ops endpoints until it stops, then releases what it opened, last first.
func TestAProcessRunsItsTasksAndClosesWhatItOpened(t *testing.T) {
	ran := make(chan struct{})
	var closed []string
	log := processtest.NewLog()
	h := testProcess(t, tracing.Config{FlushTimeout: time.Second}, log.Logger(), metrics.NewRegistry())
	h.Task(
		"shop",
		"worker",
		func(ctx context.Context) error { close(ran); <-ctx.Done(); return nil },
		process.Vital,
	)
	h.OnClose(func() { closed = append(closed, "pool") })
	h.OnClose(func() { closed = append(closed, "cache") })

	p := processtest.Start(t, log, h.Run, "ops")
	opsAddr := p.Addr("ops")
	<-ran
	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		t.Run("ops "+path, func(t *testing.T) {
			status, body := processtest.Get(t, "http://"+opsAddr+path)
			if status != http.StatusOK || (path == "/metrics" && !strings.Contains(body, "go_goroutines")) {
				t.Fatalf("%s: %d %s", path, status, body)
			}
		})
	}

	if err := p.Stop(); err != nil {
		t.Fatal(err)
	}
	h.Close()
	if want := []string{"cache", "pool"}; !slices.Equal(closed, want) {
		t.Fatalf("Close released %v; want %v", closed, want)
	}
	if res, err := http.Get("http://" + opsAddr + "/readyz"); err == nil {
		res.Body.Close()
		t.Fatal("ops still answers after shutdown")
	}
}

func TestAProcessServesItsHTTPListenerAndOps(t *testing.T) {
	log := processtest.NewLog()
	h := newPublic(t, log)
	recorder(t, h, "edge")
	p := processtest.Start(t, log, h.Run, "http", "ops")
	// Readiness checks no dependency, so a shared outage cannot pull every instance out of rotation at once.
	for _, path := range []string{"/readyz", "/healthz"} {
		if status, body := processtest.Get(
			t,
			"http://"+p.Addr("ops")+path,
		); status != http.StatusOK ||
			(path == "/readyz" && !strings.Contains(body, "ready")) {
			t.Errorf("ops %s: status %d body %s", path, status, body)
		}
	}
	// Players reach only the public listener, so the probes and the metrics are not on it.
	for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
		if status, _ := processtest.Get(t, "http://"+p.Addr("http")+path); status != http.StatusNotFound {
			t.Errorf("the public listener answered %s with %d", path, status)
		}
	}
	if status, body := processtest.Get(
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
	log := processtest.NewLog()
	h := newPublic(t, log)
	var addr string // set before the drain runs
	drained := make(chan int, 1)
	h.OnDrain(func(context.Context) {
		res, err := http.Get("http://" + addr + "/readyz") // the listener still serves while draining
		if err != nil {
			drained <- 0
			return
		}
		res.Body.Close()
		drained <- res.StatusCode
	})
	p := processtest.Start(t, log, h.Run, "http", "ops")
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
	h := testProcess(t, tracing.Config{FlushTimeout: time.Second}, processtest.NewLog().Logger(), metrics.NewRegistry())
	h.TraceRoots(func(name string) bool { return name == "shop.buy" })
	h.TraceRoots(func(name string) bool { return name == "edge.enter" })
	_, enter := h.Traces().Tracer("test").Start(context.Background(), "edge.enter")
	if !enter.IsRecording() {
		t.Fatal("a second module's entry point is not sampled")
	}
	enter.End()
	tracer := h.Traces().Tracer("test")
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
	h.Close()
	if _, after := h.Traces().Tracer("test").Start(context.Background(), "shop.buy"); after.IsRecording() {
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
		processtest.NewLog().Logger(),
		metrics.NewRegistry(),
	)
	h.TraceRoots(func(name string) bool { return name == "shop.buy" })
	_, buy := h.Traces().Tracer("test").Start(context.Background(), "shop.buy")
	buy.End()
	start := time.Now()
	h.Close()
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("Close took %v with a silent collector", took)
	}
}

// Modules share the process: one registry, each one's panics and restarts counted under its name.
func TestModulesShareTheProcessAndCountUnderTheirNames(t *testing.T) {
	var logs lockedBuffer
	reg := metrics.NewRegistry()
	h := testProcess(t, tracing.Config{FlushTimeout: time.Second}, slog.New(slog.NewJSONHandler(&logs, nil)), reg)
	edge := recorder(t, h, "edge")
	restarted := make(chan struct{})
	var runs atomic.Int32
	h.Task("shop", "restock", func(ctx context.Context) error {
		if runs.Add(1) == 1 {
			panic("empty shelf")
		}
		close(restarted)
		<-ctx.Done()
		return nil
	}, process.Restartable)
	h.Task("edge", "door", func(ctx context.Context) error { <-ctx.Done(); return nil }, process.Restartable)
	h.Task("cron", "tick", func(ctx context.Context) error { <-ctx.Done(); return nil }, process.Vital)
	edge.Do(context.Background(), panics.FlowHTTP, func() { panic("bad request") })
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- h.Run(ctx) }()
	<-restarted
	if v, ok := promtest.Series(t, reg, "finga_panics_total", "module", "cron", "flow", "http"); !ok || v != 0 {
		t.Errorf("a module with only a task has its panic series at %v (found %v), want 0", v, ok)
	}
	for _, tt := range []struct {
		metric string
		labels []string
		want   float64
	}{
		{"finga_panics_total", []string{"module", "shop", "flow", "task"}, 1},
		{"finga_panics_total", []string{"module", "edge", "flow", "http"}, 1},
		{"finga_panics_total", []string{"module", "edge", "flow", "task"}, 0},
		{"finga_task_restarts_total", []string{"module", "shop", "task", "restock"}, 1},
		{"finga_task_restarts_total", []string{"module", "edge", "task", "door"}, 0},
	} {
		if got := promtest.Sample(t, reg, tt.metric, tt.labels...); got != tt.want {
			t.Errorf("%s%v = %v, want %v", tt.metric, tt.labels, got, tt.want)
		}
	}
	if _, ok := promtest.Series(t, reg, "finga_task_restarts_total", "module", "edge", "task", "door"); !ok {
		t.Error("a restartable task that never restarted is no series at 0")
	}
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), `"module":"shop","flow":"task","panic":"empty shelf"`) {
		t.Fatalf("the restock panic was not logged under its module: %s", logs.String())
	}
}

// lockedBuffer is a log the process's goroutines can share.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// A module's recorder is one for the module, whoever asks: the wiring and the module share its counter.
func TestAModulesRecorderIsOneWhoeverAsks(t *testing.T) {
	p := testProcess(t, tracing.Config{FlushTimeout: time.Second}, slog.New(slog.DiscardHandler), metrics.NewRegistry())
	first, again, other := recorder(t, p, "shop"), recorder(t, p, "shop"), recorder(t, p, "edge")
	if first != again || first == other {
		t.Fatal("a module's recorder is not one, or two modules share one")
	}
}

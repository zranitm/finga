package dependencies

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"finga/config"
	"finga/internal/model/gamedata"
	"finga/internal/model/gamedata/gamedatatest"
	"finga/internal/model/gamedata/load"
	"finga/pkg/observability/logger"
)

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

// shipped is config/config.yaml as a test runs it: on loopback ports the kernel picks, with the game data the repo ships.
func shipped(t *testing.T) (config.Config, *gamedata.Data) {
	t.Helper()
	t.Chdir("../..")
	cfg, err := config.Load[config.Config](config.Dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Ops.Addr = "127.0.0.1:0"
	cfg.ShutdownGrace = time.Second
	data, err := load.Dir(gamedatatest.ShippedDir(t))
	if err != nil {
		t.Fatal(err)
	}
	return *cfg, data
}

// failingRun is Run against a database nothing listens on, logging into out; it returns what Run does.
func failingRun(t *testing.T, out *lockedBuffer) error {
	t.Helper()
	cfg, data := shipped(t)
	cfg.Database.URL = "postgres://nobody:nothing@127.0.0.1:1/none"
	log, err := logger.New(out, cfg.Log)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	return Run(ctx, log, cfg, data)
}

// However a run fails, the tracer provider's batch processor, which the process makes, is shut down: no exporter goroutine is left running.
func TestAFailedRunLeavesNoExporterRunning(t *testing.T) {
	t.Setenv("FINGA_TRACING_OTLP_ENDPOINT", "127.0.0.1:1") // nothing listens
	before := exporters()                                  // a test before may have left one
	var out lockedBuffer
	if err := failingRun(t, &out); err == nil {
		t.Fatalf("a run without a database went on; output %s", out.String())
	}
	deadline := time.Now().Add(5 * time.Second)
	for exporters() > before {
		if time.Now().After(deadline) {
			t.Fatalf("%d batch processors running, %d before the run", exporters(), before)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Every line of a run says whose it is, and an environment variable that names no key is warned of, not refused.
func TestARunTagsEveryLineAndWarnsOfAnUnknownVariable(t *testing.T) {
	t.Setenv("FINGA_SHOP_STOK", "7")
	var out lockedBuffer
	if err := failingRun(t, &out); err == nil {
		t.Fatalf("a run without a database went on; output %s", out.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var warned bool
	for _, line := range lines {
		if !strings.Contains(line, `"service":"finga"`) {
			t.Errorf("no service on %s", line)
		}
		warned = warned || strings.Contains(line, `"var":"FINGA_SHOP_STOK"`)
	}
	if !warned {
		t.Fatalf("no warning of FINGA_SHOP_STOK in %s", out.String())
	}
}

// exporters is how many tracer providers' batch processors run: their goroutines.
func exporters() int {
	buf := make([]byte, 1<<20)
	stacks := string(buf[:runtime.Stack(buf, true)])
	return strings.Count(
		stacks,
		"(*batchSpanProcessor).processQueue",
	) + strings.Count(
		stacks,
		"NewBatchSpanProcessor.func",
	)
}

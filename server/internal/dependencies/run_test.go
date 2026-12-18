package dependencies

import (
	"bytes"
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"finga/config"
	"finga/internal/model/gamedata"
	"finga/internal/model/gamedata/gamedatatest"
	"finga/internal/model/gamedata/load"
	"finga/internal/model/kernel"
	"finga/pkg/facade"
	"finga/pkg/runner"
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

// composes is a game of one module, shop, as f makes it.
func composes(
	closed *bool,
	f func(m *process) error,
) func(context.Context, *process, config.Config, *gamedata.Data) error {
	return func(_ context.Context, p *process, _ config.Config, _ *gamedata.Data) error {
		p.onClose(func() { *closed = true })
		return f(p)
	}
}

func TestRun(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		compose func(closed *bool) func(context.Context, *process, config.Config, *gamedata.Data) error
		wantErr string
		wantLog string
		closed  bool
	}{
		{
			"builds, runs until the context ends, and closes",
			nil,
			func(closed *bool) func(context.Context, *process, config.Config, *gamedata.Data) error {
				return composes(closed, func(*process) error { return nil })
			},
			"",
			`"msg":"stopped"`,
			true,
		},
		{
			"a bad log level stops it",
			map[string]string{"FINGA_LOG_LEVEL": "loud"},
			func(closed *bool) func(context.Context, *process, config.Config, *gamedata.Data) error {
				return composes(closed, func(*process) error { return nil })
			},
			"invalid log configuration",
			"",
			false,
		},
		{
			"a variable that names no key is warned about, not refused",
			map[string]string{"FINGA_SHOP_STOK": "7"},
			func(closed *bool) func(context.Context, *process, config.Config, *gamedata.Data) error {
				return composes(closed, func(*process) error { return nil })
			},
			"",
			`"var":"FINGA_SHOP_STOK"`,
			true,
		},
		{
			"a failed build",
			nil,
			func(closed *bool) func(context.Context, *process, config.Config, *gamedata.Data) error {
				return composes(closed, func(*process) error { return errors.New("no database") })
			},
			"no database",
			"no database",
			true,
		},
		{
			"a task that fails",
			nil,
			func(closed *bool) func(context.Context, *process, config.Config, *gamedata.Data) error {
				return composes(closed, func(p *process) error {
					m, err := p.module("shop", facade.Rules{Internal: kernel.ErrInternal})
					if err != nil {
						return err
					}
					m.Task("till", func(context.Context) error { return errors.New("till died") }, runner.Vital)
					return nil
				})
			},
			"till died",
			"till died",
			true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, data := shipped(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if tt.env["FINGA_LOG_LEVEL"] != "" { // Load refuses it; the run is handed it as a caller could
				cfg.Log.Level = tt.env["FINGA_LOG_LEVEL"]
			}
			var out lockedBuffer
			closed := false
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.wantErr == "" {
				cancel()
			}
			err := run(ctx, &out, cfg, data, tt.compose(&closed))
			if tt.wantErr == "" && err != nil ||
				tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("error %v, want %q; output %s", err, tt.wantErr, out.String())
			}
			if !strings.Contains(out.String(), tt.wantLog) || closed != tt.closed {
				t.Fatalf("closed %v, output %s", closed, out.String())
			}
		})
	}
}

// Every line the process writes says whose it is, a module's too: the process tags the service once, and the module's logger derives from that.
func TestEveryLineCarriesTheServiceAndAModuleLineItsModule(t *testing.T) {
	cfg, data := shipped(t)
	var out lockedBuffer
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	compose := func(_ context.Context, p *process, _ config.Config, _ *gamedata.Data) error {
		m, err := p.module("till", facade.Rules{Internal: kernel.ErrInternal})
		if err != nil {
			return err
		}
		m.Logger.InfoContext(context.Background(), "counted")
		return nil
	}
	if err := run(ctx, &out, cfg, data, compose); err != nil {
		t.Fatalf("%v, output %s", err, out.String())
	}
	var sawModule bool
	for line := range strings.SplitSeq(strings.TrimSpace(out.String()), "\n") {
		if !strings.Contains(line, `"service":"finga"`) {
			t.Errorf("no service on %s", line)
		}
		if strings.Contains(line, `"msg":"counted"`) {
			sawModule = strings.Contains(line, `"module":"till"`)
		}
	}
	if !sawModule {
		t.Fatalf("no module line with its module in %s", out.String())
	}
}

// However a run fails, the tracer provider's batch processor, which the process makes, is shut down: no exporter goroutine is left running.
func TestAFailedRunLeavesNoExporterRunning(t *testing.T) {
	t.Setenv("FINGA_TRACING_OTLP_ENDPOINT", "127.0.0.1:1") // nothing listens
	for _, c := range []struct {
		name    string
		env     map[string]string
		compose func(context.Context, *process, config.Config, *gamedata.Data) error
		fails   bool
	}{
		{"a failed build", nil, func(context.Context, *process, config.Config, *gamedata.Data) error { return errors.New("no database") }, true},
		{"a bad log level", map[string]string{"FINGA_LOG_LEVEL": "loud"}, func(context.Context, *process, config.Config, *gamedata.Data) error { return nil }, true},
		{"a build that works, then the context ends", nil, func(context.Context, *process, config.Config, *gamedata.Data) error { return nil }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg, data := shipped(t)
			for _, level := range c.env {
				cfg.Log.Level = level
			}
			ctx, cancel := context.WithCancel(context.Background())
			if !c.fails {
				cancel()
			}
			defer cancel()
			var out lockedBuffer
			before := exporters() // a test before may have left one
			if err := run(ctx, &out, cfg, data, c.compose); (err != nil) != c.fails {
				t.Fatalf("error %v, want failure %v, output %s", err, c.fails, out.String())
			}
			deadline := time.Now().Add(5 * time.Second)
			for exporters() > before {
				if time.Now().After(deadline) {
					t.Fatalf("%d batch processors running, %d before the run", exporters(), before)
				}
				time.Sleep(10 * time.Millisecond)
			}
		})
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

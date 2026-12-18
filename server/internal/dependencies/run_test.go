package dependencies

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/hashicorp/consul/sdk/freeport"

	"finga/config"
	"finga/internal/model/gamedata"
	"finga/internal/model/gamedata/gamedatatest"
	"finga/internal/model/gamedata/load"
	"finga/internal/model/kernel"
	"finga/pkg/facade"
	"finga/pkg/observability/metrics"
	"finga/pkg/runner"
	"finga/pkg/runner/runnertest"
)

// hungEnv makes the test binary run as the game whose drain never finishes, for the signal test to signal.
const hungEnv = "FINGA_DEPENDENCIES_HUNG"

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

// A second signal ends a shutdown that hangs, as an operator pressing Ctrl-C again expects.
func TestASecondSignalStopsAHungShutdown(t *testing.T) {
	if os.Getenv(hungEnv) == "1" {
		cfg, data := shipped(t)
		os.Exit(untilSignalled(func(ctx context.Context) int {
			hung := func(_ context.Context, p *process, _ config.Config, _ *gamedata.Data) error {
				p.onDrain(func(context.Context) { // a drain that never finishes
					_, _ = os.Stdout.WriteString("draining\n")
					time.Sleep(time.Hour)
				})
				return nil
			}
			if run(ctx, os.Stdout, cfg, data, hung) != nil {
				return 1
			}
			return 0
		}))
	}
	if runtime.GOOS == "windows" {
		t.Skip("no SIGTERM to send")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestASecondSignalStopsAHungShutdown$")
	cmd.Env = append(os.Environ(), hungEnv+"=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	lines := bufio.NewScanner(out)
	waitFor := func(text string) {
		t.Helper()
		for lines.Scan() {
			if strings.Contains(lines.Text(), text) {
				return
			}
		}
		t.Fatalf("the process never printed %q", text)
	}
	waitFor(`"msg":"starting"`)
	_ = cmd.Process.Signal(syscall.SIGTERM)
	waitFor("draining")
	_ = cmd.Process.Signal(syscall.SIGTERM)
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("the process exited with %v", err)
		}
		if ws, ok := exit.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGTERM {
			t.Fatalf("the process exited with %v, want killed by the second SIGTERM", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the second SIGTERM did not stop the process")
	}
}

// The probe a container runs: the readiness of the process the configuration names, on loopback.
func TestHealthcheck(t *testing.T) {
	cfg, _ := shipped(t)
	log := runnertest.NewLog()
	p, err := newProcess(cfg, log.Logger(), metrics.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.close)
	opsAddr := runnertest.Start(t, log, p.run, "ops").Addr("ops")
	_, port, err := net.SplitHostPort(opsAddr)
	if err != nil {
		t.Fatal(err)
	}
	// Held for the test and never bound; a port the kernel picked and freed could be bound again by another test meanwhile.
	closed := net.JoinHostPort("127.0.0.1", strconv.Itoa(freeport.GetOne(t)))

	tests := []struct {
		name string
		env  map[string]string
		want int
		out  string
	}{
		{"a ready process is healthy", map[string]string{"FINGA_OPS_ADDR": opsAddr}, 0, ""},
		{"a wildcard listen address is probed on loopback", map[string]string{"FINGA_OPS_ADDR": ":" + port}, 0, ""},
		{"a process that is not listening is not", map[string]string{"FINGA_OPS_ADDR": closed}, 1, "finga: unhealthy"},
		{"a configuration error is not", map[string]string{"FINGA_SHUTDOWN_GRACE": "0s"}, 1, "invalid configuration"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var out lockedBuffer
			code := healthcheck(ctx, &out)
			if code != tt.want || !strings.Contains(out.String(), tt.out) {
				t.Fatalf("code %d, output %q; want %d and %q", code, out.String(), tt.want, tt.out)
			}
		})
	}
}

package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// hungEnv makes the test binary run as a process whose stop never finishes, for the signal test to signal.
const hungEnv = "FINGA_CMD_HUNG"

// A second signal ends a shutdown that hangs, as an operator pressing Ctrl-C again expects.
func TestASecondSignalStopsAHungShutdown(t *testing.T) {
	if os.Getenv(hungEnv) == "1" {
		os.Exit(untilSignalled(func(ctx context.Context) int {
			_, _ = os.Stdout.WriteString("running\n")
			<-ctx.Done()
			_, _ = os.Stdout.WriteString("draining\n")
			time.Sleep(time.Hour) // a drain that never finishes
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
	waitFor("running")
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

// A configuration the game's own rules refuse, a log level among them, stops it before any game data is read or any logger exists.
func TestAStartWithABadConfigurationStopsAtOnce(t *testing.T) {
	t.Chdir("../..")
	t.Setenv("FINGA_LOG_LEVEL", "loud")
	var stderr bytes.Buffer
	if code := start(t.Context(), &stderr); code != 1 || !strings.Contains(stderr.String(), "log.level") {
		t.Fatalf("code %d, stderr %q; want 1 and the log level named", code, stderr.String())
	}
}

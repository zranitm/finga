package processtest_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"finga/config"
	"finga/internal/startup/process"
	"finga/internal/startup/process/processtest"
	"finga/pkg/observability/tracing"
)

// A task's work shows on an endpoint a little after the process is up; GetUntil waits for it.
func TestGetUntilWaitsForTheBodyToShowIt(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, "calls %d", calls.Add(1))
	}))
	defer srv.Close()
	if body := processtest.GetUntil(t, srv.URL, "calls 3"); body != "calls 3" {
		t.Fatalf("body %q", body)
	}
}

// Start reads the address from the record the process logs, so the test listens where the process bound.
func TestStartFindsTheAddressTheProcessLogs(t *testing.T) {
	log := processtest.NewLog()
	p, err := process.New(
		config.Config{
			Ops:           config.OpsSection{Addr: "127.0.0.1:0"},
			ShutdownGrace: time.Second,
			Tracing:       tracing.Config{FlushTimeout: time.Second},
		},
		log.Logger(),
		prometheus.NewRegistry(),
		"test",
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	running := processtest.Start(t, log, p.Run, "ops")
	if status, body := processtest.Get(t, "http://"+running.Addr("ops")+"/readyz"); status != http.StatusOK {
		t.Fatalf("readyz %d %s", status, body)
	}
	if err := running.Stop(); err != nil {
		t.Fatal(err)
	}
}

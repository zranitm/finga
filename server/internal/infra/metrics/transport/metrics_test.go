package transport_test

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	metrics "finga/internal/infra/metrics/transport"
	"finga/pkg/observability/metrics/promtest"
)

func TestWebSocketMetrics(t *testing.T) {
	reg := prometheus.NewRegistry()
	m, err := metrics.New(reg)
	if err != nil {
		t.Fatal(err)
	}
	m.MessageIn("Input")
	m.MessageIn("Input")
	m.MessageOut("Delta")
	m.SlowConsumer()
	m.Request("GET /api/characters", "OK", 3*time.Millisecond)
	m.Request("GET /api/characters", "UNAUTHENTICATED", time.Millisecond)
	m.Command("Attack", "OK", time.Millisecond)
	for _, c := range []struct {
		name   string
		labels []string
		want   float64
	}{
		{"finga_ws_messages_total", []string{"direction", "in", "type", "Input"}, 2},
		{"finga_ws_messages_total", []string{"direction", "out", "type", "Delta"}, 1},
		{"finga_ws_slow_consumer_disconnects_total", nil, 1},
		{"finga_http_requests_total", []string{"route", "GET /api/characters", "code", "OK"}, 1},
		{"finga_http_requests_total", []string{"route", "GET /api/characters", "code", "UNAUTHENTICATED"}, 1},
		{"finga_http_request_duration_seconds", []string{"route", "GET /api/characters"}, 2},
		{"finga_ws_commands_total", []string{"command", "Attack", "code", "OK"}, 1},
		{"finga_ws_command_duration_seconds", []string{"command", "Attack"}, 1},
	} {
		if got := promtest.Sample(t, reg, c.name, c.labels...); got != c.want {
			t.Fatalf("%s%v = %v, want %v", c.name, c.labels, got, c.want)
		}
	}
	if have := promtest.Names(t, reg); have["finga_tick_duration_seconds"] || have["finga_db_tx_duration_seconds"] {
		t.Fatalf("the transport registers metrics it never records: %v", have)
	}
}

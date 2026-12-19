// Package transport is the WebSocket transport's Prometheus metrics, the observer its server and outboxes report to.
package transport

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"finga/pkg/observability/metrics"
)

// welcomeBuckets are a Welcome's encoded bytes, 512 B to 512 KiB.
var welcomeBuckets = prometheus.ExponentialBuckets(512, 2, 11)

// callBuckets run from a sub-millisecond world command to a slow database call, in seconds.
var callBuckets = []float64{.0002, .0005, .001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5}

// Metrics are the transport's: each REST route's and WebSocket command's requests and time, the WebSocket's messages and slow consumers, and the size of each Welcome.
type Metrics struct {
	requests      *prometheus.CounterVec   // by route and code
	requestTime   *prometheus.HistogramVec // by route
	commands      *prometheus.CounterVec   // by command and code
	commandTime   *prometheus.HistogramVec // by command
	messages      *prometheus.CounterVec   // by direction (in, out) and type
	slowConsumers prometheus.Counter
	welcomeBytes  *prometheus.HistogramVec // by kind (login, rejoin)
}

// New registers the WebSocket's metrics on reg; registering twice on one registry fails.
func New(reg prometheus.Registerer) (*Metrics, error) {
	m := &Metrics{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: metrics.Namespace,
			Name:      "http_requests_total",
			Help:      "REST requests by route and the code they were answered with.",
		}, []string{"route", "code"}),
		requestTime: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: metrics.Namespace,
			Name:      "http_request_duration_seconds",
			Help:      "Time a REST request takes to answer, by route.",
			Buckets:   callBuckets,
		}, []string{"route"}),
		commands: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: metrics.Namespace,
			Name:      "ws_commands_total",
			Help:      "WebSocket commands by command and the code they ended with.",
		}, []string{"command", "code"}),
		commandTime: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: metrics.Namespace,
			Name:      "ws_command_duration_seconds",
			Help:      "Time a WebSocket command takes to run, by command.",
			Buckets:   callBuckets,
		}, []string{"command"}),
		messages: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: metrics.Namespace, Name: "ws_messages_total", Help: "WebSocket messages by direction and type.",
		}, []string{"direction", "type"}),
		slowConsumers: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: metrics.Namespace,
			Name:      "ws_slow_consumer_disconnects_total",
			Help:      "Connections closed because their send queue filled up.",
		}),
		welcomeBytes: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: metrics.Namespace,
			Name:      "ws_welcome_bytes",
			Help:      "Encoded size of each Welcome, by kind: login or rejoin.",
			Buckets:   welcomeBuckets,
		}, []string{"kind"}),
	}
	return m, metrics.Register(
		reg,
		m.requests,
		m.requestTime,
		m.commands,
		m.commandTime,
		m.messages,
		m.slowConsumers,
		m.welcomeBytes,
	)
}

// Request records a REST request: its route, the code it was answered with and how long it took.
func (m *Metrics) Request(route, code string, took time.Duration) {
	m.requests.WithLabelValues(route, code).Inc()
	m.requestTime.WithLabelValues(route).Observe(took.Seconds())
}

// Command records a WebSocket command: its type, the code it ended with and how long it took.
func (m *Metrics) Command(command, code string, took time.Duration) {
	m.commands.WithLabelValues(command, code).Inc()
	m.commandTime.WithLabelValues(command).Observe(took.Seconds())
}

// MessageIn counts a message received over the WebSocket.
func (m *Metrics) MessageIn(msgType string) { m.messages.WithLabelValues("in", msgType).Inc() }

// MessageOut counts a message sent over the WebSocket.
func (m *Metrics) MessageOut(msgType string) { m.messages.WithLabelValues("out", msgType).Inc() }

// WelcomeSent records a Welcome's encoded size; it is the signal for when its sections need skipping or compressing.
func (m *Metrics) WelcomeSent(kind string, bytes int) {
	m.welcomeBytes.WithLabelValues(kind).Observe(float64(bytes))
}

// SlowConsumer counts a connection closed because its send queue filled up.
func (m *Metrics) SlowConsumer() { m.slowConsumers.Inc() }

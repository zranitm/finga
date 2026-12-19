// Package dbxotel traces a pool's queries and connection acquires, with otelpgx.
package dbxotel

import (
	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"

	"finga/pkg/dbx"
)

// WithTracing makes each query and acquire a span of tp's under the recording span the caller's context carries; one with none starts no span, so no query alone begins a kept trace.
func WithTracing(tp trace.TracerProvider) dbx.OpenOption {
	return func(cfg *pgxpool.Config) {
		cfg.ConnConfig.Tracer = otelpgx.NewTracer(
			otelpgx.WithTracerProvider(tp),
			otelpgx.WithMeterProvider(noop.NewMeterProvider()), // the metrics are Prometheus's
		)
	}
}

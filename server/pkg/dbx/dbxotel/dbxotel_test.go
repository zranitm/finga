package dbxotel_test

import (
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/trace"

	"finga/pkg/dbx/dbxotel"
	"finga/pkg/observability/tracing"
)

const url = "postgres://u:p@127.0.0.1:1/d"

// tracerOf is the query tracer a pool gets from WithTracing over a provider whose entry points are the spans named "entry".
func tracerOf(t *testing.T) (pgx.QueryTracer, trace.TracerProvider) {
	t.Helper()
	tp, err := tracing.New(
		t.Context(),
		tracing.Config{},
		tracing.Options{Service: "test", Root: func(name string) bool { return name == "entry" }},
	)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	dbxotel.WithTracing(tp)(cfg)
	tracer, ok := cfg.ConnConfig.Tracer.(pgx.QueryTracer)
	if !ok {
		t.Fatalf("the pool's tracer is %T, not a query tracer", cfg.ConnConfig.Tracer)
	}
	return tracer, tp
}

// A query is a span only under a recording one: with no parent, or under a trace that was not kept, it starts nothing, so a query alone never begins a kept trace.
func TestAQuerySpansOnlyUnderAKeptTrace(t *testing.T) {
	tracer, tp := tracerOf(t)
	query := pgx.TraceQueryStartData{SQL: "SELECT 1"}
	for name, root := range map[string]string{"a kept trace": "entry", "another root": "other"} {
		ctx, parent := tp.Tracer("test").Start(t.Context(), root)
		child := trace.SpanFromContext(tracer.TraceQueryStart(ctx, nil, query))
		kept := root == "entry"
		if child.IsRecording() != kept || (child.SpanContext().SpanID() != parent.SpanContext().SpanID()) != kept {
			t.Errorf("a query under %s: recording %v, want %v", name, child.IsRecording(), kept)
		}
		parent.End()
	}
	if got := trace.SpanFromContext(tracer.TraceQueryStart(t.Context(), nil, query)); got.IsRecording() {
		t.Error("a query with no parent started a recording span")
	}
}

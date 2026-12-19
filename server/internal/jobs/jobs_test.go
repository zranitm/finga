package jobs_test

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"finga/config"
	"finga/internal/jobs"
	"finga/internal/process"
	"finga/pkg/observability/metrics"
	"finga/pkg/observability/tracing"
)

// store is an item store whose rows nobody reads: the jobs only hold its methods until they run.
type store struct{}

func (store) Unpublished(context.Context) (int64, error)                      { return 0, nil }
func (store) PruneKeys(context.Context, time.Time, int) (int64, error)        { return 0, nil }
func (store) PrunePublished(context.Context, time.Time, int) (int64, error)   { return 0, nil }
func (store) PruneUnpublished(context.Context, time.Time, int) (int64, error) { return 0, nil }

// restartable is the module and name of every restartable job Add put on a process built over cfg, sorted.
func restartable(t *testing.T, cfg config.Config) []string {
	t.Helper()
	reg := metrics.NewRegistry()
	p, err := process.New(cfg, slog.New(slog.DiscardHandler), reg, "test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	if err := jobs.Add(p, cfg, jobs.Modules{ItemStore: store{}}); err != nil {
		t.Fatal(err)
	}
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range families {
		if f.GetName() != "finga_task_restarts_total" {
			continue
		}
		for _, m := range f.GetMetric() {
			labels := map[string]string{}
			for _, l := range m.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			got = append(got, labels["module"]+": "+labels["task"])
		}
	}
	slices.Sort(got)
	return got
}

func TestEveryRestartableJobIsAddedUnderItsModule(t *testing.T) {
	cfg := config.Config{Tracing: tracing.Config{FlushTimeout: time.Second}}
	cfg.Item.Outbox.UnpublishedKeep = time.Hour
	want := []string{
		"account: session retention",
		"item: idempotency key retention",
		"item: market expiry",
		"item: outbox gauge",
		"item: outbox published retention",
		"item: outbox unpublished retention",
		"pvp: matcher",
		"pvp: outcomes",
		"pvp: parties",
		"social: member retention",
		"transport: streams",
		"world: parties",
	}
	if got := restartable(t, cfg); !slices.Equal(got, want) {
		t.Fatalf("restartable jobs\n%q\nwant\n%q", got, want)
	}
}

func TestUnpublishedRowsAreNotPrunedUnlessKept(t *testing.T) {
	cfg := config.Config{Tracing: tracing.Config{FlushTimeout: time.Second}}
	if got := restartable(t, cfg); slices.Contains(got, "item: outbox unpublished retention") || len(got) != 11 {
		t.Fatalf("restartable jobs %q, want 11 and none pruning unpublished rows", got)
	}
}

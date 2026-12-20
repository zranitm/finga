package e2e_test

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"finga/config"
	"finga/internal/model/gamedata"
	"finga/internal/startup/process/processtest"
	"finga/internal/startup/wiring"
	"finga/pkg/uuidv7"
	"finga/test/e2etest"
)

// seededStores are the rows the game starts over: in each store it prunes, one on either side of the cutoff.
type seededStores struct{ activeSession string }

// seedStores writes the rows before the game starts, as rows left by an earlier run.
func seedStores(ctx context.Context, url string) (seededStores, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return seededStores{}, err
	}
	defer pool.Close()
	account, ended, active := uuidv7.New(), uuidv7.New(), uuidv7.New()
	for _, stmt := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO accounts (id, username, password_hash, created_at, updated_at) VALUES ($1, 'olda', 'x', now(), now())`, []any{account}},
		{`INSERT INTO sessions (id, account_id, token_hash, created_at, updated_at, expires_at, revoked_at) VALUES
			($2, $1, '\x01', now() - interval '40 days', now() - interval '31 days', now() - interval '20 days', now() - interval '31 days'),
			($3, $1, '\x02', now(), now(), now() + interval '7 days', NULL)`, []any{account, ended, active}},
		{`INSERT INTO idempotency_keys (owner, scope, key, request_hash, response, created_at, updated_at)
			VALUES ($1, 'item.add', 'old', '\x00', '\x00', now() - interval '25 hours', now() - interval '25 hours'), ($1, 'item.add', 'new', '\x00', '\x00', now(), now())`, []any{account.String()}},
	} {
		if _, err := pool.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			return seededStores{}, err
		}
	}
	return seededStores{activeSession: active.String()}, nil
}

// startedOver runs cmd/finga's app over seeded stores.
func startedOver(t *testing.T) (*e2etest.Stack, seededStores) {
	t.Helper()
	var seeded seededStores
	s := e2etest.NewStackBuilt(
		t,
		e2etest.GameData(t),
		func(ctx context.Context, log *slog.Logger, cfg config.Config, data *gamedata.Data) error {
			var err error
			if seeded, err = seedStores(ctx, cfg.Database.URL); err != nil {
				return err
			}
			return wiring.Run(ctx, log, cfg, data)
		},
	)
	return s, seeded
}

// The game prunes each store from its start, counted under its module and store: sessions ended a month ago, and idempotency keys past the retry window.
func TestTheGamePrunesEachStoreFromItsStart(t *testing.T) {
	t.Parallel()
	s, seeded := startedOver(t)
	for _, want := range []string{
		`finga_retention_deleted_total{module="account",store="sessions"} 1` + "\n",
		`finga_retention_deleted_total{module="item",store="idempotency_keys"} 1` + "\n",
	} {
		processtest.GetUntil(t, s.Ops+"/metrics", want)
	}
	if got := s.Left(t, `SELECT id::text FROM sessions`); !slices.Equal(got, []string{seeded.activeSession}) {
		t.Errorf("sessions left %v, want only the active one", got)
	}
	if got := s.Left(t, `SELECT key FROM idempotency_keys`); !slices.Equal(got, []string{"new"}) {
		t.Errorf("keys left %v, want only the fresh one", got)
	}
}

// The world's metrics show on the game's ops page: each map's tick, a region's by its channel, a region's open channels, and every reason a save is dropped for, at 0 from the start.
func TestTheOpsPageShowsTheWorldFromItsStart(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	processtest.GetUntil(t, s.Ops+"/metrics", `finga_tick_duration_seconds_count{channel="1",map="test_region"}`)
	_, body := processtest.Get(t, s.Ops+"/metrics")
	if want := `finga_channels_open{region="test_region"} 1`; !strings.Contains(body, want) {
		t.Errorf("the ops page lacks %s", want)
	}
	for _, reason := range []string{"refused", "unexplained", "shutdown"} {
		if want := `finga_saves_dropped_total{reason="` + reason + `"} 0`; !strings.Contains(body, want) {
			t.Errorf("the ops page lacks %s", want)
		}
	}
}

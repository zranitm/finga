package config_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"finga/config"
	"finga/pkg/configload"
	"finga/pkg/dbx"
	"finga/pkg/observability/logger"
	"finga/pkg/observability/tracing"
	"finga/pkg/retention"
)

// load reads the committed file, as every binary does from server/.
func load() (*config.Config, error) {
	return configload.Load[config.Config](
		configload.Options{Path: "config.yaml", EnvPrefix: config.EnvPrefix, Strict: true},
	)
}

// wsLimits are the rates every connection's message groups have shipped with since they were constants.
var wsLimits = map[string]config.WSLimit{
	"input":     {PerTick: 1.5},
	"attack":    {PerSecond: 10, Burst: 10},
	"skill":     {PerSecond: 5, Burst: 8},
	"portal":    {PerSecond: 2, Burst: 2},
	"teleport":  {PerSecond: 2, Burst: 2},
	"channels":  {PerSecond: 1, Burst: 3},
	"bosses":    {PerSecond: 1, Burst: 3},
	"ping":      {PerSecond: 1, Burst: 3},
	"chat":      {PerSecond: 2, Burst: 6},
	"inventory": {PerSecond: 5, Burst: 5},
	"potion":    {PerSecond: 5, Burst: 5},
	"party":     {PerSecond: 2, Burst: 5},
	"points":    {PerSecond: 2, Burst: 4},
	"dialog":    {PerSecond: 5, Burst: 5},
	"pvp":       {PerSecond: 2, Burst: 4},
	"loot":      {PerSecond: 5, Burst: 5},
}

var database = dbx.Config{
	URL:                      "postgres://finga:finga@localhost:5432/finga?sslmode=disable",
	MaxConns:                 60,
	StatementTimeout:         5 * time.Second,
	LockTimeout:              2 * time.Second,
	IdleInTransactionTimeout: 10 * time.Second,
}

func TestTheDefaultsLoad(t *testing.T) {
	cfg, err := load()
	if err != nil {
		t.Fatal(err)
	}
	want := config.Config{
		HTTP: config.HTTP{
			Addr:         ":8080",
			CORSOrigins:  []string{},
			AccountLimit: config.AccountLimit{PerSecond: 2, Burst: 10},
		},
		Ops:           config.OpsSection{Addr: ":9100"},
		Admin:         config.AdminSection{Addr: "127.0.0.1:9200"},
		ShutdownGrace: 10 * time.Second,
		Tracing:       tracing.Config{FlushTimeout: 2 * time.Second},
		Log: logger.Config{
			Level:    "info",
			Format:   "json",
			Sampling: logger.Sampling{Initial: 100, Thereafter: 100},
		},
		Database: database,
		DataDir:  "data",
		WS:       config.WS{HelloTimeout: 5 * time.Second, CommandQueue: 64, Limits: wsLimits},
		Account: config.Account{
			Password:    config.Password{Time: 1, MemoryKiB: 64 * 1024, Threads: 4, Concurrent: 4, Wait: time.Second},
			Connections: config.AccountConnections{JoinTimeout: 5 * time.Second, CheckInterval: time.Minute},
			Sessions: config.AccountSessions{
				Keep:       30 * 24 * time.Hour,
				PruneEvery: time.Hour,
				PruneBatch: 1000,
				PruneGap:   100 * time.Millisecond,
			},
		},
		Item: config.Item{
			IdempotencyKeys: config.IdempotencyKeys{
				Keep:       24 * time.Hour,
				PruneEvery: 10 * time.Minute,
				PruneBatch: 1000,
				PruneGap:   100 * time.Millisecond,
			},
			Outbox: config.Outbox{
				PublishedKeep:   24 * time.Hour,
				UnpublishedKeep: 7 * 24 * time.Hour,
				PruneEvery:      10 * time.Minute,
				PruneBatch:      1000,
				PruneGap:        100 * time.Millisecond,
			},
		},
		World: config.World{
			TickRateHz:         20,
			CheckpointInterval: 30 * time.Second,
			FlushTimeout:       10 * time.Second,
			ItemCalls:          config.ItemCalls{Workers: 8, BatchMax: 32},
			Channels:           config.Channels{Cap: 150, Idle: 5 * time.Minute},
		},
		Social: config.Social{
			Members: config.Members{
				Keep:       time.Hour,
				PruneEvery: 5 * time.Minute,
				PruneBatch: 1000,
				PruneGap:   100 * time.Millisecond,
			},
		},
	}
	if !reflect.DeepEqual(*cfg, want) {
		t.Fatalf("got  %+v\nwant %+v", *cfg, want)
	}
}

// Load reads the server's file from config/ where the binary runs, with the FINGA_ overrides on top.
func TestLoadReadsTheFileAndItsOverrides(t *testing.T) {
	t.Chdir("..")
	t.Setenv("FINGA_SHUTDOWN_GRACE", "7s")
	cfg, err := config.Load[config.Config](config.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Ops.Addr != ":9100" || cfg.DataDir != "data" || cfg.ShutdownGrace != 7*time.Second {
		t.Errorf("loaded ops %q, data %q, grace %v", cfg.Ops.Addr, cfg.DataDir, cfg.ShutdownGrace)
	}
}

// A value its section's rules refuse, and a key no field names, stop the load and name themselves; a variable that names no key is not an error, as a shell's own FINGA_ variables must not stop the server.
func TestLoadRefusesWhatNoFieldTakes(t *testing.T) {
	file, err := os.ReadFile("config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("a value the rules refuse", func(t *testing.T) {
		t.Chdir("..")
		t.Setenv("FINGA_SHUTDOWN_GRACE", "0s")
		if _, err := config.Load[config.Config](
			config.Dir,
		); err == nil ||
			!strings.Contains(err.Error(), "shutdown_grace") {
			t.Fatalf("a zero grace was taken: %v", err)
		}
	})
	t.Run("a key no field names", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "config"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(
			filepath.Join(dir, "config", "config.yaml"),
			append(file, "colour: red\n"...),
			0o600,
		); err != nil {
			t.Fatal(err)
		}
		t.Chdir(dir)
		if _, err := config.Load[config.Config](config.Dir); err == nil || !strings.Contains(err.Error(), "colour") {
			t.Fatalf("an unknown key was taken: %v", err)
		}
	})
	t.Run("a missing file", func(t *testing.T) {
		t.Chdir(t.TempDir())
		if _, err := config.Load[config.Config](config.Dir); err == nil ||
			!strings.Contains(err.Error(), filepath.Join("config", "config.yaml")) {
			t.Fatalf("a missing file was not named: %v", err)
		}
	})
}

// An override names the module's section: FINGA_<MODULE>_<KEY>.
func TestAnOverrideReachesItsModulesSection(t *testing.T) {
	t.Setenv("FINGA_WORLD_ITEM_CALLS_WORKERS", "2")
	t.Setenv("FINGA_ACCOUNT_SESSIONS_PRUNE_BATCH", "50")
	cfg, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.World.ItemCalls.Workers != 2 || cfg.Account.Sessions.PruneBatch != 50 ||
		cfg.Item.IdempotencyKeys.PruneBatch != 1000 {
		t.Fatalf("world %+v, account %+v, item %+v", cfg.World, cfg.Account, cfg.Item)
	}
}

func TestABrowserOriginMustBeAURL(t *testing.T) {
	t.Setenv("FINGA_HTTP_CORS_ORIGINS", "http://localhost:4173,not a url")
	if _, err := load(); err == nil || !strings.Contains(err.Error(), "cors_origins") {
		t.Fatalf("err %v", err)
	}
}

// A key kept for less than an hour could expire inside a caller's retries, running the command twice.
func TestAKeysRetentionIsAtLeastAnHour(t *testing.T) {
	for keep, valid := range map[string]bool{"1m": false, "59m": false, "1h": true, "24h": true} {
		t.Run(keep, func(t *testing.T) {
			t.Setenv("FINGA_ITEM_IDEMPOTENCY_KEYS_KEEP", keep)
			if _, err := load(); (err == nil) != valid {
				t.Fatalf("keep %s: %v", keep, err)
			}
		})
	}
}

// Each account's REST bucket refills and holds at least one call, so every account can be served.
func TestAnAccountsRESTBucketRefillsAndHoldsACall(t *testing.T) {
	for key, valid := range map[string]bool{"PER_SECOND=0.5": true, "PER_SECOND=0": false, "BURST=1": true, "BURST=0": false} {
		t.Run(key, func(t *testing.T) {
			name, value, _ := strings.Cut(key, "=")
			t.Setenv("FINGA_HTTP_ACCOUNT_LIMIT_"+name, value)
			if _, err := load(); (err == nil) != valid {
				t.Fatalf("%s: %v", key, err)
			}
		})
	}
}

// A message group's bucket refills and holds at least one message, by the second or by the tick, so every connection can
// be served: a rate and a burst both set, or a per-tick one.
func TestAWebSocketLimitRefillsAndHoldsAMessage(t *testing.T) {
	shipped, err := os.ReadFile("config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, was, now string
		valid          bool
	}{
		{"the shipped numbers", "attack: { per_second: 10, burst: 10 }", "attack: { per_second: 10, burst: 10 }", true},
		{"a slower rate", "attack: { per_second: 10, burst: 10 }", "attack: { per_second: 0.5, burst: 1 }", true},
		{"no rate", "attack: { per_second: 10, burst: 10 }", "attack: { burst: 10 }", false},
		{"no burst", "attack: { per_second: 10, burst: 10 }", "attack: { per_second: 10 }", false},
		{"a negative rate", "attack: { per_second: 10, burst: 10 }", "attack: { per_second: -1, burst: 10 }", false},
		{"a per-tick rate", "input: { per_tick: 1.5 }", "input: { per_tick: 2 }", true},
		{"a negative per-tick rate", "input: { per_tick: 1.5 }", "input: { per_tick: -1 }", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(string(shipped), tt.was) {
				t.Fatalf("config.yaml no longer holds %q", tt.was)
			}
			path := filepath.Join(t.TempDir(), "config.yaml")
			edited := strings.Replace(string(shipped), tt.was, tt.now, 1)
			if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := configload.Load[config.Config](
				configload.Options{Path: path, EnvPrefix: config.EnvPrefix, Strict: true},
			)
			if (err == nil) != tt.valid {
				t.Fatalf("%s: %v", tt.now, err)
			}
		})
	}
}

// The unpublished TTL is off at 0, for Stage 2's relay; a published row always goes in time.
func TestTheOutboxsUnpublishedTTLCanBeOff(t *testing.T) {
	for key, valid := range map[string]bool{"UNPUBLISHED_KEEP=0": true, "UNPUBLISHED_KEEP=-1h": false, "PUBLISHED_KEEP=0": false} {
		t.Run(key, func(t *testing.T) {
			name, value, _ := strings.Cut(key, "=")
			t.Setenv("FINGA_ITEM_OUTBOX_"+name, value)
			if _, err := load(); (err == nil) != valid {
				t.Fatalf("%s: %v", key, err)
			}
		})
	}
}

// A node back within its 30 s grace re-registers its players from what social kept, so keep never drops below a few minutes.
func TestMembersAreKeptAFewMinutesAtLeast(t *testing.T) {
	for keep, valid := range map[string]bool{"30s": false, "4m": false, "5m": true, "1h": true} {
		t.Run(keep, func(t *testing.T) {
			t.Setenv("FINGA_SOCIAL_MEMBERS_KEEP", keep)
			if _, err := load(); (err == nil) != valid {
				t.Fatalf("keep %s: %v", keep, err)
			}
		})
	}
}

// A retention section runs as the library's policy field for field, so a swapped pair would prune on the wrong clock.
func TestARetentionSectionIsThePolicyItNames(t *testing.T) {
	r := config.Retention{Keep: time.Hour, PruneEvery: 2 * time.Minute, PruneBatch: 7, PruneGap: 3 * time.Second}
	want := retention.Policy{Keep: time.Hour, Every: 2 * time.Minute, Batch: 7, Gap: 3 * time.Second}
	if got := r.Policy(); got != want {
		t.Errorf("a section: %+v, want %+v", got, want)
	}
	o := config.Outbox{
		PublishedKeep: time.Hour, UnpublishedKeep: time.Minute,
		PruneEvery: 2 * time.Minute, PruneBatch: 7, PruneGap: 3 * time.Second,
	}
	want.Keep = 30 * time.Minute
	if got := o.Policy(30 * time.Minute); got != want {
		t.Errorf("the outbox: %+v, want %+v", got, want)
	}
}

// Package e2etest is the end-to-end tests' support: the game over a fresh database on loopback ports, its players and their clients, and the checks the tests share; only tests import it.
package e2etest

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/consul/sdk/freeport"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace/noop"

	migrateapp "finga/cmd/migrate/app"
	"finga/config"
	"finga/internal/application/item"
	handleritem "finga/internal/handler/item"
	"finga/internal/handler/transport"
	"finga/internal/model/gamedata"
	"finga/internal/model/gamedata/load"
	"finga/internal/model/kernel"
	repository "finga/internal/repository/item"
	"finga/pkg/configload"
	"finga/pkg/dbx"
	"finga/pkg/dbx/dbxprom"
	"finga/pkg/facade"
	"finga/pkg/module"
	"finga/pkg/observability/logger"
	"finga/pkg/observability/tracing"
	"finga/pkg/pgtest"
	"finga/pkg/runner/runnertest"
)

// Cluster is the test binary's Postgres, its template migrated as cmd/migrate migrates; Main starts it, and a binary run by LazyMain gets it on first use.
var Cluster *pgtest.Cluster

// startCluster starts the Postgres a test binary runs its tests over.
func startCluster() *pgtest.Cluster {
	cluster, err := pgtest.Start(context.Background(), func(ctx context.Context, pool *pgxpool.Pool) error {
		_, err := migrateapp.Apply(ctx, pool) // the sequence, as cmd/migrate applies it
		return err
	})
	if err != nil {
		panic(err)
	}
	return cluster
}

// Main runs a test binary's tests over Cluster, for its TestMain to exit with.
func Main(m *testing.M) int {
	Cluster = startCluster()
	defer func() { _ = Cluster.Close(context.Background()) }()
	return m.Run()
}

var clusterOnce sync.Once

// LazyMain runs a test binary's tests, and brings Cluster up on the first test that needs it: a package whose other tests never touch the database needs no Postgres.
func LazyMain(m *testing.M) int {
	code := m.Run()
	if Cluster != nil {
		_ = Cluster.Close(context.Background())
	}
	return code
}

// postgres is Cluster, started on the first call when Main did not start it.
func postgres() *pgtest.Cluster {
	clusterOnce.Do(func() {
		if Cluster == nil {
			Cluster = startCluster()
		}
	})
	return Cluster
}

// Run runs the game over cfg and the game data until ctx ends, as dependencies.Run does; a test may compose less.
type Run func(ctx context.Context, cfg config.Config, data *gamedata.Data) error

// Stack is the game over a fresh database: cmd/finga's app, every module in one process, on loopback ports.
type Stack struct {
	T     *testing.T
	URL   string // the players' listener
	Ops   string // /healthz, /readyz and /metrics
	Admin string // the private admin API, on as in dev
	DB    *pgxpool.Pool
	Items *item.Module // the item module on a host of its own over the same database, for rows that call it directly
	Data  string       // the game data every module loads
	Cfg   config.Config
	run   Run // cmd/finga's app, or a test's composition
	Stop  func()

	readOnce sync.Once // Data read, once
	read     *gamedata.Data
	readErr  error
}

// gameData is the data the game plays, read once for the stack: every start of the game, a restart too, builds over it.
func (s *Stack) gameData() (*gamedata.Data, error) {
	s.readOnce.Do(func() { s.read, s.readErr = load.Dir(s.Data) })
	return s.read, s.readErr
}

// GameData is the data the game plays, for a test that reads a map.
func (s *Stack) GameData() (*gamedata.Data, error) { return s.gameData() }

const grace = time.Second

// ItemConfig is the item module's, for the game and for the module a row calls directly.
var ItemConfig = config.Item{
	IdempotencyKeys: config.IdempotencyKeys{Keep: 24 * time.Hour, PruneEvery: time.Hour, PruneBatch: 1000},
	Outbox: config.Outbox{
		PublishedKeep:   24 * time.Hour,
		UnpublishedKeep: 7 * 24 * time.Hour,
		PruneEvery:      time.Hour,
		PruneBatch:      1000,
	},
}

// cheapPasswords keeps the stack's hashing fast; production's cost is in config/config.yaml.
var cheapPasswords = config.Password{Time: 1, MemoryKiB: 8 * 1024, Threads: 1, Concurrent: 2, Wait: time.Second}

// limitRaise is how many times faster than production a test stack's message groups refill and how many times as much they hold: a test
// waits on the server's ticks and answers, not on a message limit, and nothing here tests those limits (the transport's tests do).
const limitRaise = 100

// raisedWSLimits are config.yaml's ws.limits, the groups the server has, each limitRaise times as generous.
func raisedWSLimits(t *testing.T) map[string]config.WSLimit {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	cfg, err := configload.Load[config.Config](configload.Options{
		Path:   filepath.Join(filepath.Dir(file), "..", "..", "config", "config.yaml"),
		Strict: true,
	})
	if err != nil {
		t.Fatalf("the shipped configuration: %v", err)
	}
	limits := make(map[string]config.WSLimit, len(cfg.WS.Limits))
	for group, l := range cfg.WS.Limits {
		limits[group] = config.WSLimit{
			PerSecond: l.PerSecond * limitRaise,
			Burst:     l.Burst * limitRaise,
			PerTick:   l.PerTick * limitRaise,
		}
	}
	return limits
}

// NewStackBuilt runs the game composed by run over the game data in data, its config as edits change it.
func NewStackBuilt(t *testing.T, data string, run Run, edits ...func(*config.Config)) *Stack {
	t.Helper()
	at := FreeAddrs(t, 3)
	s := &Stack{
		T:     t,
		URL:   "http://" + at[0],
		Ops:   "http://" + at[1],
		Admin: "http://" + at[2],
		Data:  data,
		run:   run,
		Cfg: config.Config{
			HTTP: config.HTTP{
				Addr:         at[0],
				CORSOrigins:  []string{"http://localhost:5173"},
				AccountLimit: config.AccountLimit{PerSecond: 2, Burst: 10},
			}, // the limit is config.yaml's, which TestTheDefaultsLoad pins
			Ops:           config.OpsSection{Addr: at[1]},
			Admin:         config.AdminSection{Addr: at[2], Enabled: true},
			ShutdownGrace: grace,
			Log:           logger.Config{Level: "warn", Format: "json", Sampling: logger.Sampling{Initial: 100, Thereafter: 100}},
			Tracing:       tracing.Config{FlushTimeout: time.Second},
			DataDir:       data,
			Database:      dbx.Config{URL: postgres().URL(t), MaxConns: 12},
			WS:            config.WS{HelloTimeout: 5 * time.Second, CommandQueue: 64, Limits: raisedWSLimits(t)},
			Account: config.Account{
				Password:    cheapPasswords,
				Sessions:    config.AccountSessions{Keep: 30 * 24 * time.Hour, PruneEvery: time.Hour, PruneBatch: 1000},
				Connections: config.AccountConnections{JoinTimeout: 5 * time.Second, CheckInterval: time.Minute},
			},
			Item: ItemConfig,
			World: config.World{
				TickRateHz:         20,
				CheckpointInterval: 30 * time.Second,
				FlushTimeout:       10 * time.Second,
				ItemCalls:          config.ItemCalls{Workers: 2, BatchMax: 32},
				Channels:           config.Channels{Cap: 150, Idle: 5 * time.Minute},
			},
			Social: config.Social{Members: config.Members{Keep: time.Hour, PruneEvery: time.Hour, PruneBatch: 1000}},
		},
	}
	for _, edit := range edits {
		edit(&s.Cfg)
	}
	s.start()
	t.Cleanup(func() { s.Stop() })
	pool, err := pgxpool.New(context.Background(), s.Cfg.Database.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	loaded, err := s.gameData() // the one the game was built over: the item module shares it rather than reading it again
	if err != nil {
		t.Fatal(err)
	}
	s.DB, s.Items = pool, itemsOn(t, s.Cfg, loaded)
	return s
}

// ItemsOver is the item module on a host never run, over cfg's database: what a row asks of it goes through the module's rules, as a world's call does.
func ItemsOver(t *testing.T, cfg config.Config) *item.Module {
	t.Helper()
	return itemsOn(t, cfg, nil)
}

// itemsOn is ItemsOver over game data already loaded from cfg's data directory, or loading it when data is nil.
func itemsOn(t *testing.T, cfg config.Config, data *gamedata.Data) *item.Module {
	t.Helper()
	var err error
	if data == nil {
		if data, err = load.Dir(cfg.DataDir); err != nil {
			t.Fatal(err)
		}
	}
	errs, err := transport.NewErrorTable(handleritem.ErrorRows)
	if err != nil {
		t.Fatal(err)
	}
	registry := prometheus.NewRegistry()
	tasks, err := module.NewTasks(registry)
	if err != nil {
		t.Fatal(err)
	}
	m, err := module.New(
		"item",
		module.Process{
			Logger:   runnertest.NewLog().Logger(),
			Registry: registry,
			Traces:   noop.NewTracerProvider(),
			Tasks:    tasks,
			Roots:    &module.Roots{},
		},
		facade.Rules{ReasonOf: errs.ReasonOf, Internal: kernel.ErrInternal},
	)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := dbx.Open(t.Context(), cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	dbMetrics, err := dbxprom.New(registry, "item")
	if err != nil {
		t.Fatal(err)
	}
	items, err := item.New(
		item.Deps{
			Calls:    m.Calls,
			Logger:   m.Logger,
			Registry: m.Registry(),
			Tasks:    m,
			Config:   cfg.Item,
			Data:     data,
			Store:    repository.New(pool, dbMetrics),
			Dice:     item.SystemDice(),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// FreeAddrs are n loopback addresses outside the kernel's ephemeral range, so a restart can bind them again.
func FreeAddrs(t *testing.T, n int) []string {
	t.Helper()
	var addrs []string
	for _, port := range freeport.GetN(t, n) {
		addrs = append(addrs, net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	}
	return addrs
}

// buildWithin is how long the game may take to come up before it listens: the shipped Willowmere's generation and walk grid take minutes under coverage; stacks run on the stand-ins, bar a smoke test.
const buildWithin = 5 * time.Minute

// start runs the game until the test ends, on the stack's addresses each time.
func (s *Stack) start() {
	s.T.Helper()
	data, err := s.gameData()
	if err != nil {
		s.T.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.run(ctx, s.Cfg, data) }()
	s.Stop = func() {
		cancel()
		if err := <-done; err != nil {
			s.T.Errorf("the game stopped with %v", err)
		}
		s.Stop = func() {}
	}
	runnertest.Ready(s.T, s.Ops+"/readyz", buildWithin+runnertest.ReadyWithin, done)
}

// Restart stops the game as a deploy does, then starts a fresh process on the same addresses: what it held in memory is gone, what it saved stays.
func (s *Stack) Restart() {
	s.T.Helper()
	s.Stop()
	s.start()
}

type response struct {
	Status int
	Body   map[string]any
}

// Call makes an HTTP request of the stack's API, with token if not empty, and decodes its JSON body.
func (s *Stack) Call(method, path, token string, body any) response {
	s.T.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			s.T.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, s.URL+path, &buf)
	if err != nil {
		s.T.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.T.Fatal(err)
	}
	defer res.Body.Close()
	out := response{Status: res.StatusCode}
	raw, _ := io.ReadAll(res.Body)
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out.Body); err != nil {
			s.T.Fatalf("%s %s: body %q is not JSON", method, path, raw)
		}
	}
	return out
}

// MustStatus fails the test unless r's status is want.
func (s *Stack) MustStatus(r response, want int) {
	s.T.Helper()
	if r.Status != want {
		s.T.Fatalf("status %d, want %d: %v", r.Status, want, r.Body)
	}
}

package wiring

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"finga/internal/infra/push/message"

	clientv1 "finga/api/gen/client/v1"
	"finga/config"
	adapter "finga/internal/adapter/world"
	"finga/internal/application/item"
	"finga/internal/application/world"
	"finga/internal/application/world/loot"
	metricsworld "finga/internal/infra/metrics/world"
	"finga/internal/infra/push"
	"finga/internal/model/gamedata"
	"finga/internal/startup/jobs"
	"finga/internal/startup/process"
	"finga/pkg/dbx"
	"finga/pkg/dbx/dbxotel"
	"finga/pkg/observability/metrics"
	"finga/pkg/transient"
	"finga/test/e2etest"
)

func TestMain(m *testing.M) {
	os.Exit(e2etest.LazyMain(m))
}

// flakyItems is the item module failing the world's next grants: before them as a module down would, after them as a lost reply would.
type flakyItems struct {
	*item.Module
	before, after atomic.Int32
	mu            sync.Mutex
	offered       []string // every item's key the world asked to grant, each once
	golds         []string // and every gold line's
}

func (f *flakyItems) AddMany(ctx context.Context, actor item.Actor, drops []item.AddRequest) (item.Batch, error) {
	f.mu.Lock()
	for _, d := range drops {
		list := &f.offered
		if d.TemplateID == "" {
			list = &f.golds
		}
		if !slices.Contains(*list, d.Key) {
			*list = append(*list, d.Key)
		}
	}
	f.mu.Unlock()
	if f.before.Add(-1) >= 0 {
		return item.Batch{}, fmt.Errorf("%w: the item module is down", transient.ErrUnavailable)
	}
	b, err := f.Module.AddMany(ctx, actor, drops)
	if err == nil && f.after.Add(-1) >= 0 {
		return item.Batch{}, context.DeadlineExceeded // granted, but the answer came too late
	}
	return b, err
}

func (f *flakyItems) keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.offered)
}

// goldKeys are the gold lines the world asked to credit, each once.
func (f *flakyItems) goldKeys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.golds)
}

// run is Run with f's build in place of the game's.
func (f *flakyItems) run(ctx context.Context, log *slog.Logger, cfg config.Config, data *gamedata.Data) error {
	p, err := process.New(cfg, log, metrics.NewRegistry(), buildVersion)
	if err != nil {
		return err
	}
	defer p.Close()
	built, err := f.build(ctx, p, cfg, data)
	if err != nil {
		return err
	}
	if err := jobs.Add(p, cfg, built); err != nil {
		return err
	}
	return p.Run(ctx)
}

// build is the package's build, which it must keep matching, with the world granting through f.
func (f *flakyItems) build(
	ctx context.Context,
	p *process.Process,
	cfg config.Config,
	data *gamedata.Data,
) (jobs.Modules, error) {
	errs, err := ErrorTable()
	if err != nil {
		return jobs.Modules{}, err
	}
	db, err := dbx.Open(ctx, cfg.Database, dbxotel.WithTracing(p.Traces()))
	if err != nil {
		return jobs.Modules{}, err
	}
	p.OnClose(db.Close)
	router := push.NewRouter(p.Logger("online"), p.Recorder("online"))
	accounts, err := buildAccount(p, cfg, db, router.Account())
	if err != nil {
		return jobs.Modules{}, err
	}
	if f.Module, err = buildItem(p, data, db, router.Item()); err != nil {
		return jobs.Modules{}, err
	}
	characters, err := buildCharacter(p, data, f.Module, db)
	if err != nil {
		return jobs.Modules{}, err
	}
	parties := buildSocial(data, router.Social())
	rec := p.Recorder("world")
	p.TraceRoots(loot.EntryPoint)
	meters, err := metricsworld.New(p.Registry(), world.DropReasons())
	if err != nil {
		return jobs.Modules{}, err
	}
	game, err := world.New(p.Logger("world"), rec, meters, p.Traces(), cfg.World, data, world.Ports{
		Push:       router.World(message.NewCache()),
		Social:     adapter.NewSocial(parties, rec),
		Equipment:  adapter.NewEquipment(f),
		Loot:       adapter.NewLoot(f),
		BatchMax:   item.MaxBatch,
		Saver:      adapter.NewSaver(characters),
		Characters: adapter.NewCharacters(characters),
		Starter:    adapter.NewStarter(f),
	})
	if err != nil {
		return jobs.Modules{}, err
	}
	matches, err := buildPvp(p, data, game, parties, characters, f.Module, db, router.Pvp())
	if err != nil {
		return jobs.Modules{}, err
	}
	players, err := buildOnline(p, cfg, router, onlineModules{
		Account: accounts,
		Item:    f.Module,
		World:   game,
		Social:  parties,
		Pvp:     matches,
	})
	if err != nil {
		return jobs.Modules{}, err
	}
	err = buildTransport(
		ctx,
		p,
		cfg,
		errs,
		players,
		transportModules{
			Account:   accounts,
			Character: characters,
			Item:      f.Module,
			World:     game,
			Social:    parties,
			Pvp:       matches,
		},
	)
	if err != nil {
		return jobs.Modules{}, err
	}
	return jobs.Modules{
		Account: accounts,
		Item:    f.Module,
		Social:  parties,
		World:   game,
		Pvp:     matches,
		Keeper:  players.Keeper,
	}, nil
}

// The world's grants meet an item module that fails some of them, before and after they commit: each take's items are asked again under their keys, and every item lands once.
func TestGrantsTheItemModuleFailsLandOnceEach(t *testing.T) {
	t.Parallel()
	flaky := &flakyItems{}
	flaky.before.Store(3)
	flaky.after.Store(3)
	s := e2etest.NewStackBuilt(
		t,
		e2etest.GameData(t, append(e2etest.QuickSlimes(t), e2etest.LootRules(1, "60s"))...),
		flaky.run,
	) // every kill a pouch, for the takes to meet the failures soon
	token, id := s.CreateCharacter(t, "ola", "Ola", "warrior")
	s.Place(t, id, "willowmere", e2etest.Spots(t).SlimeField, 144, 0)
	ola := e2etest.NewLooter(s.Join(t, token, id))
	deadline := time.Now().Add(30 * time.Second)
	for flaky.after.Load() >= 0 && time.Now().Before(deadline) { // until every failure was met, and a grant after them
		ola.Farm(time.Second)
	}
	if flaky.after.Load() >= 0 {
		t.Fatal("the item module still had failures to give after 30 s of farming")
	}
	if !ola.Clear(15 * time.Second) { // the last kills' pouches are taken, any item still being asked again
		t.Fatalf("Ola's pouches still down after 15 s: %v", ola.Pouches)
	}
	// Each item the world asked for lands once, asked again until it does, and its owner hears of it once: the database and the pushes agree.
	var landed, events, drops, collected int
	converged := ola.Until(15*time.Second, func() bool {
		keys := flaky.keys()
		collected = 0
		for _, l := range ola.Loots {
			if l.GetKind() == clientv1.LootKind_LOOT_KIND_TAKEN && l.GetOwnerId() == id {
				collected += len(l.GetItems())
			}
		}
		if err := s.DB.QueryRow(context.Background(), `
			SELECT count(DISTINCT e.cause_id) FILTER (WHERE e.cause_id = ANY($2::uuid[])), count(*), count(DISTINCT e.cause_id)
			FROM item_events e JOIN items i ON i.id = e.item_id
			WHERE i.owner_id = $1 AND e.cause_type = 'drop'`, id, keys).Scan(&landed, &events, &drops); err != nil {
			t.Fatal(err)
		}
		return landed == len(keys) && events == drops && drops == len(keys) && collected == drops
	})
	if !converged || drops == 0 {
		t.Fatalf(
			"of %d drops offered, %d landed; %d grant events under %d drops, %d told collected; want each offered drop granted once and told once",
			len(flaky.keys()),
			landed,
			events,
			drops,
			collected,
		)
	}
	// The kills' gold goes through the same failures: each share the world offered is credited once, under its key, and the wallet is the sum of them.
	var credited, goldEvents int
	var balance, sum int64
	golds := flaky.goldKeys()
	converged = ola.Until(15*time.Second, func() bool {
		golds = flaky.goldKeys()
		if err := s.DB.QueryRow(context.Background(), `
			SELECT count(DISTINCT cause_id) FILTER (WHERE cause_id = ANY($2::uuid[])), count(*), coalesce(sum(delta), 0)
			FROM wallet_events WHERE character_id = $1 AND cause_type = 'drop'`, id, golds).Scan(&credited, &goldEvents, &sum); err != nil {
			t.Fatal(err)
		}
		if err := s.DB.QueryRow(context.Background(), `SELECT coalesce((SELECT balance FROM wallets WHERE character_id = $1), 0)`, id).
			Scan(&balance); err != nil {
			t.Fatal(err)
		}
		return len(golds) > 0 && credited == len(golds) && goldEvents == len(golds) && balance == sum
	})
	if !converged {
		t.Fatalf(
			"of %d gold shares offered, %d credited in %d events, the wallet holding %d of the %d they add up to; want each credited once",
			len(golds),
			credited,
			goldEvents,
			balance,
			sum,
		)
	}
	if len(ola.Failures) != 0 {
		t.Fatalf("failures %+v", ola.Failures)
	}
	s.CheckInvariants(t)
	_, w := s.Welcome(t, "ola", id)
	held := map[string]int{}
	for _, it := range w.GetInventory() {
		held[it.GetTemplate()] += int(it.GetQuantity())
	}
	var revision int64
	if err := s.DB.QueryRow(context.Background(), `SELECT revision FROM inventory_revisions WHERE owner_id = $1`, id).
		Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if want := s.InventoryTotals(t, id); !maps.Equal(held, want) || w.GetInventoryRevision() != uint64(revision) {
		t.Fatalf(
			"Ola is welcomed with %v at revision %d, the database holds %v at %d",
			held,
			w.GetInventoryRevision(),
			want,
			revision,
		)
	}
}

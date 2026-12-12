package instance_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/instance"
	"finga/internal/application/world/itemcalls"
	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
	"finga/internal/shared/sim"
	"finga/pkg/transient"
)

var errTooLow = errors.New("level too low")

// fakeEquipment answers every equip and unequip with answer or err, each call waiting for gate when it is set.
type fakeEquipment struct {
	mu       sync.Mutex
	equips   []model.EquipCall
	unequips []model.UnequipCall
	enhances []model.EnhanceCall
	forged   model.Enhancing // what a forge try answers with
	answer   model.Equipped
	err      error
	gate     chan struct{}
	boom     bool // the call panics
}

func (f *fakeEquipment) Equip(ctx context.Context, c model.EquipCall) (model.Equipped, error) {
	f.mu.Lock()
	f.equips = append(f.equips, c)
	f.mu.Unlock()
	return f.wait(ctx)
}

func (f *fakeEquipment) Unequip(ctx context.Context, c model.UnequipCall) (model.Equipped, error) {
	f.mu.Lock()
	f.unequips = append(f.unequips, c)
	f.mu.Unlock()
	return f.wait(ctx)
}

func (f *fakeEquipment) Enhance(ctx context.Context, c model.EnhanceCall) (model.Enhancing, error) {
	f.mu.Lock()
	f.enhances = append(f.enhances, c)
	f.mu.Unlock()
	if _, err := f.wait(ctx); err != nil {
		return model.Enhancing{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.forged, nil
}

func (f *fakeEquipment) wait(ctx context.Context) (model.Equipped, error) {
	if f.boom {
		panic("the item module broke")
	}
	f.mu.Lock()
	gate := f.gate
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return model.Equipped{}, ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.answer, f.err
}

func (f *fakeEquipment) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.equips) + len(f.unequips)
}

// runningPool is an item-call pool whose workers run until the test ends.
func runningPool(t *testing.T) *itemcalls.Pool {
	t.Helper()
	pool := itemcalls.NewPool(
		itemcalls.Deps{Observer: idleJobs{}, Panics: worldtest.DiscardPanics()},
		itemcalls.Options{Workers: 2},
	)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); _ = pool.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	return pool
}

// sword is an equip's answer: the sword leaves Equip-tab slot 0 for the weapon slot, giving 12 attack and 30 max HP, at revision 5.
func sword() model.Equipped {
	item := &model.SlotItem{
		ID:       kernel.NewItemID(),
		Template: "wooden_sword",
		Quantity: 1,
		Stats:    &progression.ItemStats{PhysicalAttack: 12, MaxHP: 30},
	}
	return model.Equipped{
		Slots:     []model.Slot{{Tab: gamedata.Equip, Slot: 0}},
		Equipment: []model.EquipSlot{{Slot: "weapon", Item: item}},
		Worn:      model.Worn{Revision: 5, Items: []model.WornItem{{Template: item.Template, Stats: *item.Stats}}},
	}
}

func eventsOf[T any](s *worldtest.Sink) []T {
	var out []T
	for _, e := range s.All() {
		if v, ok := e.(T); ok {
			out = append(out, v)
		}
	}
	return out
}

// equipAsync asks inst to equip on its own goroutine and returns where its answer lands.
func equipAsync(inst *instance.Instance, id kernel.CharacterID, conn string) <-chan error {
	done := make(chan error, 1)
	go func() { done <- inst.Equip(context.Background(), id, conn, "k-1", kernel.NewItemID(), "") }()
	return done
}

func tick(n int) {
	time.Sleep(time.Duration(n) * worldtest.TickInterval)
	synctest.Wait()
}

func TestEquipChangesStatsOnlyOnceTheResultArrives(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		eq := &fakeEquipment{answer: sword(), gate: make(chan struct{})}
		inst, stop := worldtest.Run(t, data, nil, worldtest.Options{Equipment: eq, ItemCalls: runningPool(t)})
		defer stop()
		p := atSpawn(data, "Ayla")
		p.Connection = "c1"
		s := join(t, inst, p)
		before, _ := s.Own(p.ID)

		done := equipAsync(inst, p.ID, "c1")
		tick(3)
		if got := eventsOf[model.StatsChanged](s); len(got) != 0 {
			t.Fatalf("stats changed before the item module answered: %+v", got)
		}
		if v, _ := s.Own(p.ID); v.MaxHP != before.MaxHP {
			t.Fatalf("max HP %d before the answer, want %d", v.MaxHP, before.MaxHP)
		}
		close(eq.gate)
		tick(2)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if c := eq.equips[0]; c.Character != p.ID || c.Account != p.Account || c.Key != "k-1" || c.Level != 1 ||
			c.Class != kernel.Class("warrior") ||
			c.Stats != (gamedata.Stats{STR: 7, DEX: 7, INT: 7, AGI: 7, VIT: 7}) {
			t.Fatalf("call %+v; want the live level, class and own stats", c)
		}
		inv, stats := eventsOf[model.InventoryChanged](s), eventsOf[model.StatsChanged](s)
		if len(inv) != 1 || inv[0].Revision != 5 || len(inv[0].Equipment) != 1 ||
			inv[0].Equipment[0].Slot != "weapon" ||
			len(inv[0].Slots) != 1 {
			t.Fatalf("inventory changes %+v", inv)
		}
		if len(stats) != 1 || stats[0].Sheet == nil || stats[0].MaxHP != before.MaxHP+30 ||
			stats[0].Sheet.DerivedWorn.PhysicalAttack != 12 ||
			stats[0].Sheet.DerivedWorn.MaxHP != 30 {
			t.Fatalf("stats changes %+v; want 30 more max HP and the sword's 12 attack as the equipment's share", stats)
		}
		if v, _ := s.Own(p.ID); v.MaxHP != before.MaxHP+30 {
			t.Fatalf("max HP %d everyone sees, want %d", v.MaxHP, before.MaxHP+30)
		}
	})
}

func TestARefusedEquipChangesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		eq := &fakeEquipment{err: errTooLow}
		inst, stop := worldtest.Run(t, data, nil, worldtest.Options{Equipment: eq, ItemCalls: runningPool(t)})
		defer stop()
		p := atSpawn(data, "Ayla")
		p.Connection = "c1"
		s := join(t, inst, p)
		done := equipAsync(inst, p.ID, "c1")
		tick(2)
		if err := <-done; !errors.Is(err, errTooLow) {
			t.Fatalf("err = %v, want the item module's refusal", err)
		}
		if got := len(eventsOf[model.StatsChanged](s)) + len(eventsOf[model.InventoryChanged](s)); got != 0 {
			t.Fatalf("%d events after a refusal", got)
		}
	})
}

func TestEquipIsRefusedBeforeTheCall(t *testing.T) {
	t.Run("for a dead character", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			data := worldtest.LoadData(t)
			eq := &fakeEquipment{answer: sword()}
			inst, stop := worldtest.RunMap(
				t,
				data,
				arena(t, time.Hour),
				nil,
				worldtest.Options{Equipment: eq, ItemCalls: runningPool(t), Transfer: &transferRecorder{}},
			)
			defer stop()
			tick(1)
			p := warriorAt(nextToSlime)
			p.HP, p.Connection = 1, "c1"
			untilDead(t, join(t, inst, p), p.ID) // the slime's hop kills
			done := equipAsync(inst, p.ID, "c1")
			tick(1)
			if err := <-done; !errors.Is(err, kernel.ErrCharacterDead) || eq.calls() != 0 {
				t.Fatalf("err = %v after %d calls, want ErrCharacterDead and none", err, eq.calls())
			}
		})
	})
	t.Run("from a connection that doesn't hold the character", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			data := worldtest.LoadData(t)
			eq := &fakeEquipment{answer: sword()}
			inst, stop := worldtest.Run(t, data, nil, worldtest.Options{Equipment: eq, ItemCalls: runningPool(t)})
			defer stop()
			p := atSpawn(data, "Ayla")
			p.Connection = "c1"
			join(t, inst, p)
			done := equipAsync(inst, p.ID, "c2")
			tick(1)
			if err := <-done; !errors.Is(err, transient.ErrUnavailable) || eq.calls() != 0 {
				t.Fatalf("err = %v after %d calls, want unavailable and none", err, eq.calls())
			}
		})
	})
}

func TestUnequipLowersHPToTheNewMaximum(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		eq := &fakeEquipment{
			answer: model.Equipped{Equipment: []model.EquipSlot{{Slot: "hat"}}, Worn: model.Worn{Revision: 4}},
		}
		inst, stop := worldtest.Run(t, data, nil, worldtest.Options{Equipment: eq, ItemCalls: runningPool(t)})
		defer stop()
		p := atSpawn(data, "Ayla")
		p.Connection, p.Worn = "c1", model.Worn{
			Revision: 3,
			Items:    []model.WornItem{{Template: "leather_cap", Stats: progression.ItemStats{MaxHP: 50}}},
		}
		p.HP = 194 // full with the hat's 50 HP
		s := join(t, inst, p)
		if v, _ := s.Own(p.ID); v.MaxHP != 194 || v.HP != 194 {
			t.Fatalf("joined %+v; want the hat's 50 HP in a full 194", v)
		}
		if err := inst.Unequip(context.Background(), p.ID, "c1", "k-2", "hat", nil); err != nil {
			t.Fatal(err)
		}
		tick(1)
		stats := eventsOf[model.StatsChanged](s)
		if len(stats) != 1 || stats[0].MaxHP != 144 || stats[0].HP != 144 {
			t.Fatalf("stats %+v; want HP down to the new maximum, 144", stats)
		}
		if c := eq.unequips[0]; c.EquipSlot != "hat" || c.ToSlot != nil || c.Key != "k-2" {
			t.Fatalf("call %+v", c)
		}
	})
}

// A result older than what the player wears, such as one that arrived after a rejoin read newer, changes nothing.
func TestAStaleResultChangesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		eq := &fakeEquipment{answer: sword()} // revision 5
		inst, stop := worldtest.Run(t, data, nil, worldtest.Options{Equipment: eq, ItemCalls: runningPool(t)})
		defer stop()
		p := atSpawn(data, "Ayla")
		p.Connection, p.Worn = "c1", model.Worn{Revision: 7}
		s := join(t, inst, p)
		if err := inst.Equip(context.Background(), p.ID, "c1", "k-1", kernel.NewItemID(), ""); err != nil {
			t.Fatal(err)
		}
		tick(1)
		if got := eventsOf[model.StatsChanged](s); len(got) != 0 {
			t.Fatalf("a stale result changed stats: %+v", got)
		}
	})
}

func TestWornStatsAtJoinAndLevelUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		inst, stop := worldtest.RunMap(t, data, arena(t, time.Hour), nil, worldtest.Options{})
		defer stop()
		tick(1)
		p := warriorAt(nextToSlime)
		p.Exp, p.Worn = 18, model.Worn{
			Revision: 2,
			Items: []model.WornItem{
				{Template: "wooden_sword", Stats: progression.ItemStats{PhysicalAttack: 10}},
				{Template: "leather_cap", Stats: progression.ItemStats{MaxHP: 30}},
			},
		}
		s := join(t, inst, p)
		if v, _ := s.Own(p.ID); v.MaxHP != 174 {
			t.Fatalf("max HP %d at join, want 144 and the worn 30", v.MaxHP)
		}
		_ = inst.Attack(p.ID, 0, model.EntityRef{}) // two hits kill the slime, its 8 EXP a level
		tick(18)
		_ = inst.Attack(p.ID, 0, model.EntityRef{})
		tick(1)
		lus := eventsOf[model.LevelUp](s)
		if len(lus) != 1 || lus[0].MaxHP != 192 || lus[0].HP != 192 || lus[0].Sheet.DerivedWorn.MaxHP != 30 {
			t.Fatalf("level-ups %+v; want max HP 162 and the worn 30, restored, with the equipment's share", lus)
		}
	})
}

// A player whose equip is in flight stays on the map until it settles, so the result applies where the player is.
func TestAnEquipInFlightHoldsThePlayerOnItsMap(t *testing.T) {
	t.Run("before a portal", func(t *testing.T) {
		for _, tt := range []struct {
			name   string
			walked bool // out of the portal before the call settles
		}{{"taken once it settles", false}, {"not once walked out", true}} {
			t.Run(tt.name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					data := worldtest.LoadData(t)
					eq := &fakeEquipment{answer: sword(), gate: make(chan struct{})}
					tr := &transferRecorder{}
					inst, stop := worldtest.Run(
						t,
						data,
						nil,
						worldtest.Options{Equipment: eq, ItemCalls: runningPool(t), Transfer: tr},
					)
					defer stop()
					portal := worldtest.Town(data).Portals[0]
					p := worldtest.NewPlayer("Ayla", portal.At.X, portal.At.Z)
					p.Connection = "c1"
					s := join(t, inst, p)
					done := equipAsync(inst, p.ID, "c1")
					tick(1)
					_ = answered(
						func() error { return inst.EnterPortal(context.Background(), p.ID, 0) },
					) // pressed once, not waited on, as the client does // pressed once, as the client does
					tick(1)
					if moved(tr) != 0 {
						t.Fatal("took a portal with an equip in flight")
					}
					if tt.walked {
						_ = inst.Input(p.ID, 1, sim.Input{Down: true}, 0)
						tick(20)
						_ = inst.Input(p.ID, 2, sim.Input{}, 0)
						tick(1)
						if v, _ := s.Own(
							p.ID,
						); math.Hypot(
							v.State.X-portal.At.X,
							v.State.Z-portal.At.Z,
						) <= portal.Radius {
							t.Fatalf("still in the portal at %+v", v.State)
						}
					}
					close(eq.gate)
					tick(1)
					if err := <-done; err != nil {
						t.Fatal(err)
					}
					tick(1)
					if tt.walked { // back in: the press was spent when the call settled
						_ = inst.Input(p.ID, 3, sim.Input{Up: true}, 0)
						tick(20)
						_ = inst.Input(p.ID, 4, sim.Input{}, 0)
						tick(2)
						if v, _ := s.Own(
							p.ID,
						); math.Hypot(
							v.State.X-portal.At.X,
							v.State.Z-portal.At.Z,
						) > portal.Radius {
							t.Fatalf("not back in the portal at %+v", v.State)
						}
					}
					tr.mu.Lock()
					defer tr.mu.Unlock()
					switch {
					case tt.walked && len(tr.moved) != 0:
						t.Fatalf("moved %+v; want the press dropped once the player walked out", tr.moved)
					case !tt.walked && (len(tr.moved) != 1 || !reflect.DeepEqual(tr.moved[0].Worn, sword().Worn)):
						t.Fatalf("moved %+v; want the press taken once the equip settled, carrying the sword", tr.moved)
					}
				})
			})
		}
	})
}

// The server joins a character again through the same connection after a broken stream; an answer to the earlier join's call must not end one of the new join's.
func TestAnAnswerToAnEarlierJoinLeavesTheNewJoinsCallsCounted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		first := make(chan struct{})
		eq := &fakeEquipment{answer: sword(), gate: first}
		tr := &transferRecorder{}
		inst, stop := worldtest.Run(
			t,
			data,
			nil,
			worldtest.Options{Equipment: eq, ItemCalls: runningPool(t), Transfer: tr},
		)
		defer stop()
		at := worldtest.Town(data).Portals[0].At
		p := worldtest.NewPlayer("Ayla", at.X, at.Z)
		p.Connection = "c1"
		join(t, inst, p)
		earlier := equipAsync(inst, p.ID, "c1")
		tick(1)
		join(t, inst, p)
		close(first)
		tick(1)
		if err := <-earlier; err != nil {
			t.Fatal(err)
		}
		second := make(chan struct{})
		eq.mu.Lock()
		eq.gate = second
		eq.mu.Unlock()
		done := equipAsync(inst, p.ID, "c1")
		tick(1)
		_ = answered(
			func() error { return inst.EnterPortal(context.Background(), p.ID, 0) },
		) // pressed once, not waited on, as the client does
		tick(1)
		if moved(tr) != 0 {
			t.Fatal("took a portal with an equip in flight")
		}
		close(second)
		tick(1)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}

func moved(tr *transferRecorder) int {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	return len(tr.moved)
}

// A panic in an item call settles its caller with an error, as a failure would, and brings down what the call held: the player is no longer held back from a match by a call that will never answer.
func TestAPanickingItemCallSettlesItsCaller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		eq := &fakeEquipment{answer: sword(), boom: true}
		inst, stop := worldtest.Run(
			t,
			data,
			nil,
			worldtest.Options{Equipment: eq, ItemCalls: runningPool(t), Transfer: &transferRecorder{}},
		)
		defer stop()
		p := atSpawn(data, "Ayla")
		p.Connection = "c1"
		join(t, inst, p)
		done := equipAsync(inst, p.ID, "c1")
		tick(2)
		select {
		case err := <-done:
			if err == nil {
				t.Fatal("the equip of a panicking item module answered nothing wrong")
			}
		default:
			t.Fatal("the caller of a panicking item call was never answered")
		}
		ring, _ := data.Map("ring")
		handed := make(chan error, 1)
		go func() { handed <- inst.ToMatch(context.Background(), p.ID, "m-1", ring.ID, ring.Sides[0][0]) }()
		tick(2)
		select {
		case err := <-handed:
			if err != nil {
				t.Fatalf("the hand-off after the panicked call: %v", err)
			}
		default:
			t.Fatal("the hand-off waits on a call that panicked: the player's call count never came down")
		}
	})
}

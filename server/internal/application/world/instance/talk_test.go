package instance_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"finga/internal/application/world/worldtest"
	model "finga/internal/model/world"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/sim"
	"finga/pkg/transient"
)

// The town guide stands in town; reach is 1.875 m from it to the character's middle, in 3D.
func TestTalk(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		inst, stop := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{CheckpointInterval: time.Hour})
		defer stop()
		p := besideNPC(t, data, "Ayla", "town_guide")
		p.Level, p.Connection = 2, "c1"
		p.Quests = model.Quests{"slime_cleanup": {Status: model.QuestActive, Progress: []int{4}}}
		s := join(t, inst, p)
		talk := func(conn, npc string) error {
			err := inst.Talk(context.Background(), p.ID, conn, npc, 0)
			tick(1)
			return err
		}

		if err := talk("c1", "town_guide"); err != nil {
			t.Fatal(err)
		}
		got := eventsOf[model.NpcDialog](s)
		want := model.NpcDialog{NPC: "town_guide",
			Gives: []model.QuestOffer{
				{Quest: "slime_cleanup", State: model.OfferActive},
				{Quest: "sticky_samples", State: model.OfferUnmet, Unmet: model.Unmet{Quests: []string{"slime_cleanup"}}},
				{Quest: "meet_the_trainers", State: model.OfferUnmet, Unmet: model.Unmet{Quests: []string{"slime_cleanup"}}},
				{Quest: "ready_for_the_wilds", State: model.OfferUnmet, Unmet: model.Unmet{Quests: []string{"slime_cleanup"}}},
			},
			Takes: []model.QuestTurnIn{{Quest: "slime_cleanup", Ready: false}},
		}
		if len(got) != 1 {
			t.Fatalf("dialogs %+v", got)
		}
		got[0].Tick = 0
		if !reflect.DeepEqual(got[0], want) {
			t.Fatalf("dialog %+v, want %+v", got[0], want)
		}

		for _, c := range []struct {
			name, conn, npc string
			want            error
		}{
			{"an NPC on another map", "c1", "nobody", model.ErrNpcOutOfReach},
			{"a connection that doesn't hold the character", "c2", "town_guide", transient.ErrUnavailable},
		} {
			if err := talk(c.conn, c.npc); !errors.Is(err, c.want) {
				t.Fatalf("%s: %v, want %v", c.name, err, c.want)
			}
		}
		worldtest.Walk(inst, p.ID, 0, sim.Input{Right: true}, 10) // 2.5 m aside: out of reach
		if err := talk("c1", "town_guide"); !errors.Is(err, model.ErrNpcOutOfReach) {
			t.Fatalf("out of reach: %v", err)
		}
		if n := len(eventsOf[model.NpcDialog](s)); n != 1 {
			t.Fatalf("%d dialogs; a refused talk sends none", n)
		}
	})
}

func TestTalkWhileDeadIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		inst, stop := worldtest.RunMap(t, data, arena(t, time.Hour), nil, worldtest.Options{Transfer: &transferRecorder{}})
		defer stop()
		tick(1)
		p := warriorAt(nextToSlime)
		p.HP, p.Connection = 1, "c1"
		untilDead(t, join(t, inst, p), p.ID) // the slime's hop kills
		tick(1)
		if err := inst.Talk(context.Background(), p.ID, "c1", "town_guide", 0); !errors.Is(err, model.ErrCharacterDead) {
			t.Fatalf("err = %v, want ErrCharacterDead", err)
		}
	})
}

// A checkpoint carries a copy of the whole quest log, which the tick may change while the saver reads it.
func TestACheckpointCarriesACopyOfTheQuestLog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		cps := &worldtest.Checkpoints{}
		inst, stop := worldtest.RunMap(t, data, worldtest.Town(data), cps, worldtest.Options{CheckpointInterval: time.Hour})
		defer stop()
		p := besideNPC(t, data, "Ayla", "town_guide")
		p.Connection = "c1"
		p.Quests = model.Quests{"slime_cleanup": {Status: model.QuestActive, Progress: []int{4}}}
		join(t, inst, p)
		if err := inst.Leave(p.ID, "c1", nil); err != nil {
			t.Fatal(err)
		}
		tick(1)
		saved := cps.Drain()
		if len(saved) != 1 || !reflect.DeepEqual(saved[0].Quests, p.Quests) {
			t.Fatalf("checkpoints %+v", saved)
		}
		p.Quests["slime_cleanup"].Progress[0] = 9
		if saved[0].Quests["slime_cleanup"].Progress[0] != 4 {
			t.Fatal("the checkpoint shares the log's counts")
		}
	})
}

// besideNPC is a new player named name a metre in front of NPC id, in its talk reach.
func besideNPC(t *testing.T, data *gamedata.Data, name, id string) model.Player {
	t.Helper()
	npc, ok := data.NPC(id)
	if !ok {
		t.Fatalf("no NPC %s", id)
	}
	sin, cos := math.Sincos(npc.Yaw)
	return worldtest.NewPlayer(name, npc.At.X+sin, npc.At.Z+cos)
}

// atSpawn is a new player named name at the test town's spawn.
func atSpawn(data *gamedata.Data, name string) model.Player {
	at := worldtest.Town(data).PlayerSpawn
	return worldtest.NewPlayer(name, at.X, at.Z)
}

// A shop call asks the world for the shop of an NPC within reach, each time: the player's place is the world's, so the stock and the reach are checked here.
func TestShopIsTheShopOfAnNPCWithinReach(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		inst, stop := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{CheckpointInterval: time.Hour})
		defer stop()
		p := besideNPC(t, data, "Ayla", "willowbrook_shopkeeper")
		p.Level, p.Connection = 2, "c1"
		join(t, inst, p)
		shop := func(conn, npc string) (model.Shop, error) {
			s, err := inst.Shop(context.Background(), p.ID, conn, npc)
			tick(1)
			return s, err
		}
		got, err := shop("c1", "willowbrook_shopkeeper")
		keeper, _ := data.NPC("willowbrook_shopkeeper")
		if err != nil || len(got.Items) != len(keeper.Shop.Potions)+len(keeper.Shop.Gear) || !got.Sells("red_potion") || got.Sells("orange_potion") || got.Sells("dragonfang") {
			t.Fatalf("shop %+v, %v; want its potions and gear", got, err)
		}
		if potion, _ := data.Item("red_potion"); got.Items[0] != (model.ShopItem{Template: "red_potion", Price: potion.Price}) {
			t.Fatalf("the first item %+v, want the red potion at its price", got.Items[0])
		}
		for _, c := range []struct {
			name, conn, npc string
			want            error
		}{
			{"an NPC out of reach", "c1", "town_guide", model.ErrNpcOutOfReach},
			{"an NPC on another map", "c1", "palmwater_shopkeeper", model.ErrNpcOutOfReach},
			{"no such NPC", "c1", "nobody", model.ErrNpcOutOfReach},
			{"a connection that doesn't hold the character", "c2", "willowbrook_shopkeeper", transient.ErrUnavailable},
		} {
			if _, err := shop(c.conn, c.npc); !errors.Is(err, c.want) {
				t.Fatalf("%s: %v, want %v", c.name, err, c.want)
			}
		}
		worldtest.Walk(inst, p.ID, 0, sim.Input{Right: true}, 10) // 2.5 m aside: out of reach
		if _, err := shop("c1", "willowbrook_shopkeeper"); !errors.Is(err, model.ErrNpcOutOfReach) {
			t.Fatalf("out of reach: %v", err)
		}
	})
}

func TestShopWhileDeadIsRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		inst, stop := worldtest.RunMap(t, data, arena(t, time.Hour), nil, worldtest.Options{Transfer: &transferRecorder{}})
		defer stop()
		tick(1)
		p := warriorAt(nextToSlime)
		p.HP, p.Connection = 1, "c1"
		untilDead(t, join(t, inst, p), p.ID)
		tick(1)
		if _, err := inst.Shop(context.Background(), p.ID, "c1", "willowbrook_shopkeeper"); !errors.Is(err, model.ErrCharacterDead) {
			t.Fatalf("err = %v, want ErrCharacterDead", err)
		}
	})
}

func TestAnNPCWithinReachThatKeepsNoShopHasNone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		data := worldtest.LoadData(t)
		inst, stop := worldtest.RunMap(t, data, worldtest.Town(data), nil, worldtest.Options{CheckpointInterval: time.Hour})
		defer stop()
		p := besideNPC(t, data, "Ayla", "town_guide")
		p.Level, p.Connection = 2, "c1"
		join(t, inst, p)
		_, err := inst.Shop(context.Background(), p.ID, "c1", "town_guide")
		tick(1)
		if !errors.Is(err, model.ErrNpcOutOfReach) {
			t.Fatalf("the guide's shop: %v, want ErrNpcOutOfReach", err)
		}
	})
}

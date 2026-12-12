package e2e_test

import (
	"context"
	"net"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/coder/websocket"

	"finga/config"
	"finga/internal/dependencies"
	"finga/internal/shared/adminapi"
	"finga/internal/shared/host"
	"finga/internal/shared/progression"
	"finga/pkg/uuidv7"
	"finga/test/e2etest"
)

// The admin API writes as a session's account, on that account's characters only, through the modules' rules and only while the world doesn't hold the character.
func TestTheAdminAPI(t *testing.T) {
	t.Parallel()
	s := newStack(t)
	ada, id := s.CreateCharacter(t, "ada", "Ada", "warrior")
	bob, _ := s.CreateCharacter(t, "bob", "Bob", "warrior")
	admin := adminapi.Client{URL: s.Admin, HTTP: &http.Client{Timeout: 10 * time.Second}}
	ctx := t.Context()
	c, err := admin.Character(ctx, ada, id)
	if err != nil || c.Level != 1 {
		t.Fatalf("Ada at %+v (%v); want level 1", c, err)
	}
	progress := adminapi.Progress{
		Class:              c.Class,
		MapID:              "willowmere",
		X:                  513,
		Y:                  0,
		Z:                  162.5,
		Yaw:                -1.25,
		HP:                 1,
		Energy:             5,
		Level:              5,
		UnspentPoints:      12,
		UnspentSkillPoints: 4,
		Quests:             []adminapi.Quest{{ID: "slime_cleanup", Status: "active", Progress: []int{3}}},
	}

	t.Run("progress", func(t *testing.T) {
		if err := admin.SetProgress(ctx, ada, id, progress); err != nil {
			t.Fatal(err)
		}
		if c, err = admin.Character(
			ctx,
			ada,
			id,
		); err != nil || c.Level != 5 || c.UnspentPoints != 12 ||
			c.UnspentSkillPoints != 4 {
			t.Fatalf("Ada at %+v (%v); want level 5 with 12 points and 4 skill points unspent", c, err)
		}
		var level, count int
		var z, yaw float32
		if err := s.DB.QueryRow(context.Background(), `SELECT c.level, c.pos_z, c.yaw, q.progress[1] FROM characters c JOIN character_quests q ON q.character_id = c.id WHERE c.id = $1 AND q.quest_id = 'slime_cleanup'`, id).
			Scan(&level, &z, &yaw, &count); err != nil ||
			level != 5 ||
			z != 162.5 ||
			yaw != -1.25 ||
			count != 3 {
			t.Fatalf("the database holds level %d, z %v, yaw %v, quest count %d (%v)", level, z, yaw, count, err)
		}
	})

	t.Run("progress the game data doesn't allow", func(t *testing.T) {
		for name, edit := range map[string]func(*adminapi.Progress){
			"an unknown class":     func(p *adminapi.Progress) { p.Class = "paladin" },
			"an unknown map":       func(p *adminapi.Progress) { p.MapID = "nowhere" },
			"a level past the cap": func(p *adminapi.Progress) { p.Level = 31 },
			"level 0":              func(p *adminapi.Progress) { p.Level = 0 },
			"a level past int32":   func(p *adminapi.Progress) { p.Level = 1 << 32 },
			"HP past the max":      func(p *adminapi.Progress) { p.HP = 100_000 },
			"energy past the max":  func(p *adminapi.Progress) { p.Energy = 11 },
			"an unknown quest": func(p *adminapi.Progress) {
				p.Quests = []adminapi.Quest{{ID: "no_such_quest", Status: "active", Progress: []int{1}}}
			},
			"a count past its objective": func(p *adminapi.Progress) {
				p.Quests = []adminapi.Quest{{ID: "slime_cleanup", Status: "active", Progress: []int{11}}}
			},
			"two counts for one objective": func(p *adminapi.Progress) {
				p.Quests = []adminapi.Quest{{ID: "slime_cleanup", Status: "active", Progress: []int{1, 1}}}
			},
		} {
			bad := progress
			edit(&bad)
			if code, reason := e2etest.Status(
				admin.SetProgress(ctx, ada, id, bad),
			); code != http.StatusUnprocessableEntity ||
				reason != "bad_progress" {
				t.Errorf("%s: %d %s; want 422 bad_progress", name, code, reason)
			}
		}
		if c, err := admin.Character(ctx, ada, id); err != nil || c.Level != 5 {
			t.Fatalf("Ada at %+v (%v) after the refusals; want level 5 still", c, err)
		}
	})

	t.Run("waypoints", func(t *testing.T) {
		if err := admin.FindWaypoints(ctx, ada, id, []string{"sunmeadow", "oakshade"}); err != nil {
			t.Fatal(err)
		}
		var first time.Time
		if err := s.DB.QueryRow(context.Background(), `SELECT found_at FROM character_waypoints WHERE character_id = $1 AND waypoint_id = 'oakshade'`, id).
			Scan(&first); err != nil {
			t.Fatal(err)
		}
		if err := admin.FindWaypoints(
			ctx,
			ada,
			id,
			[]string{"oakshade", "willowbrook"},
		); err != nil { // again, with one more
			t.Fatal(err)
		}
		c, err := admin.Character(ctx, ada, id)
		slices.Sort(c.Waypoints)
		if err != nil || !slices.Equal(c.Waypoints, []string{"oakshade", "sunmeadow", "willowbrook"}) {
			t.Fatalf("Ada found %v (%v); want the three, none twice and none lost", c.Waypoints, err)
		}
		var again time.Time
		if err := s.DB.QueryRow(context.Background(), `SELECT found_at FROM character_waypoints WHERE character_id = $1 AND waypoint_id = 'oakshade'`, id).
			Scan(&again); err != nil ||
			!again.Equal(first) {
			t.Fatalf("Oakshade found at %v, then %v (%v); want the first time kept", first, again, err)
		}
		for name, ids := range map[string][]string{"an unknown waypoint": {"nowhere"}, "one listed twice": {"sunmeadow_east", "sunmeadow_east"}, "no id": {""}} {
			if code, _ := e2etest.Status(admin.FindWaypoints(ctx, ada, id, ids)); code < 400 || code >= 500 {
				t.Errorf("%s: %d; want a refusal", name, code)
			}
		}
		if c, err := admin.Character(ctx, ada, id); err != nil || len(c.Waypoints) != 3 {
			t.Fatalf("Ada found %v (%v) after the refusals; want the three still", c.Waypoints, err)
		}
	})

	t.Run("pieces", func(t *testing.T) {
		count := func(q string, args ...any) (n int) {
			if err := s.DB.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		// a boss's piece and a rank's: no player path grants either from here, the admin's unlock gives any
		if n, err := admin.UnlockPieces(ctx, ada, id, []string{"knight_plate", "helm_silver"}); err != nil || n != 2 {
			t.Fatalf("unlocked %d (%v); want both", n, err)
		}
		if n := count(
			`SELECT count(*) FROM account_pieces p JOIN characters c ON c.account_id = p.account_id WHERE c.id = $1 AND p.cause_type = 'admin' AND p.item_id IS NULL`,
			id,
		); n != 2 {
			t.Fatalf("%d admin entries in Ada's wardrobe; want 2", n)
		}
		if n, err := admin.UnlockPieces(
			ctx,
			ada,
			id,
			[]string{"helm_silver", "veteran_plate"},
		); err != nil ||
			n != 1 { // again, with one more: only the new is added
			t.Fatalf("unlocked %d (%v); want only the one Ada lacked", n, err)
		}
		if n := count(
			`SELECT count(*) FROM account_pieces p JOIN characters c ON c.account_id = p.account_id WHERE c.id = $1`,
			id,
		); n != 3 {
			t.Fatalf("%d pieces after the second unlock; want three, none twice and none lost", n)
		}
		if n := count(`SELECT count(*) FROM item_events WHERE kind = 'collected'`); n != 0 {
			t.Fatalf("%d collected events; an unlock writes none", n)
		}
		for name, ids := range map[string][]string{"an unknown piece": {"no_such_piece"}, "one known and one unknown": {"mage_robe", "no_such_piece"}} {
			if code, _ := e2etest.Status(unlock(ctx, admin, ada, id, ids)); code < 400 || code >= 500 {
				t.Errorf("%s: %d; want a refusal", name, code)
			}
		}
		if n := count(
			`SELECT count(*) FROM account_pieces p JOIN characters c ON c.account_id = p.account_id WHERE c.id = $1`,
			id,
		); n != 3 {
			t.Fatalf("%d pieces after the refusals; want the three still, the whole call refused", n)
		}
	})

	t.Run("items", func(t *testing.T) {
		before := s.InventoryTotals(t, id)["red_potion"]
		key := uuidv7.NewString()
		for range 2 { // granted once under its key
			if err := admin.Grant(
				ctx,
				ada,
				id,
				adminapi.Grant{Key: key, Template: "red_potion", Quantity: 7},
			); err != nil {
				t.Fatal(err)
			}
		}
		items, err := admin.Items(ctx, ada, id)
		if err != nil {
			t.Fatal(err)
		}
		held := 0
		for _, it := range items {
			if it.Template == "red_potion" {
				held += it.Quantity
			}
		}
		if got := s.InventoryTotals(t, id)["red_potion"]; got != before+7 || held != got {
			t.Fatalf("%d red potions, then %d, listed as %d; want 7 more, granted once", before, got, held)
		}
		err = admin.Grant(
			ctx,
			ada,
			id,
			adminapi.Grant{Key: uuidv7.NewString(), Template: "knight_sword", Quantity: 1},
		) // equipment needs its roll
		if code, reason := e2etest.Status(err); code != http.StatusUnprocessableEntity || reason == "" {
			t.Fatalf("a sword without its roll: %v; want 422 with the item rule's reason", err)
		}
	})

	t.Run("gold and a weapon's enhancement", func(t *testing.T) {
		before, err := admin.Character(ctx, ada, id)
		if err != nil {
			t.Fatal(err)
		}
		gold := adminapi.GoldGrant{Key: uuidv7.NewString(), Amount: 500}
		for range 2 { // credited once under its key
			if err := admin.GrantGold(ctx, ada, id, gold); err != nil {
				t.Fatal(err)
			}
		}
		if after, err := admin.Character(ctx, ada, id); err != nil || after.Gold != before.Gold+500 {
			t.Fatalf("gold %d, then %d (%v); want 500 more, credited once", before.Gold, after.Gold, err)
		}
		for name, g := range map[string]adminapi.GoldGrant{"no gold": {Key: uuidv7.NewString()}, "a bad key": {Key: "nope", Amount: 5}} {
			if code, reason := e2etest.Status(
				admin.GrantGold(ctx, ada, id, g),
			); code != http.StatusBadRequest ||
				reason != "bad_body" {
				t.Errorf("%s: %d %s; want 400 bad_body", name, code, reason)
			}
		}

		if err := admin.Grant(
			ctx,
			ada,
			id,
			adminapi.Grant{
				Key:      uuidv7.NewString(),
				Template: "wooden_sword",
				Quantity: 1,
				Roll:     &progression.ItemStats{PhysicalAttack: 10},
			},
		); err != nil {
			t.Fatal(err)
		}
		var sword string
		items, err := admin.Items(ctx, ada, id)
		if err != nil {
			t.Fatal(err)
		}
		var potion string
		for _, it := range items {
			switch it.Template {
			case "wooden_sword":
				sword = it.ID
			case "red_potion":
				potion = it.ID
			}
		}
		if err := admin.RaiseEnhancement(ctx, ada, id, adminapi.Enhancement{Item: sword, Level: 9}); err != nil {
			t.Fatal(err)
		}
		if err := admin.RaiseEnhancement(
			ctx,
			ada,
			id,
			adminapi.Enhancement{Item: sword, Level: 4},
		); err != nil { // only up
			t.Fatal(err)
		}
		level := func() (n int) {
			if err := s.DB.QueryRow(context.Background(), `SELECT enhancement FROM items WHERE id = $1`, sword).
				Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		if n := level(); n != 9 {
			t.Fatalf("the sword at +%d; want +9, a lower level leaving it as it is", n)
		}
		listed, _ := admin.Items(ctx, ada, id)
		if !slices.ContainsFunc(listed, func(it adminapi.Item) bool { return it.ID == sword && it.Enhancement == 9 }) {
			t.Fatalf("items %+v; want the sword listed at +9", listed)
		}
		for name, e := range map[string]adminapi.Enhancement{
			"a potion":      {Item: potion, Level: 3},
			"past +15":      {Item: sword, Level: 16},
			"an unknown id": {Item: uuidv7.NewString(), Level: 3},
			"a bad id":      {Item: "nope", Level: 3},
		} {
			if code, _ := e2etest.Status(admin.RaiseEnhancement(ctx, ada, id, e)); code < 400 || code >= 500 {
				t.Errorf("%s: %d; want a refusal", name, code)
			}
		}
		if n := level(); n != 9 {
			t.Fatalf("the sword at +%d after the refusals; want +9", n)
		}
	})

	t.Run("a character on a map", func(t *testing.T) {
		p, _ := s.Join(t, ada, id)
		ada = p.Token // Hello rotated it
		if code, reason := e2etest.Status(
			admin.SetProgress(ctx, ada, id, progress),
		); code != http.StatusConflict ||
			reason != "character_online" {
			t.Fatalf("progress for Ada on a map: %d %s; want 409 character_online", code, reason)
		}
		if code, reason := e2etest.Status(
			admin.FindWaypoints(ctx, ada, id, []string{"sunmeadow_east"}),
		); code != http.StatusConflict ||
			reason != "character_online" {
			t.Fatalf("waypoints for Ada on a map: %d %s; want 409 character_online", code, reason)
		}
		if code, reason := e2etest.Status(
			admin.RaiseEnhancement(ctx, ada, id, adminapi.Enhancement{Item: uuidv7.NewString(), Level: 3}),
		); code != http.StatusConflict ||
			reason != "character_online" {
			t.Fatalf("an enhancement for Ada on a map: %d %s; want 409 character_online", code, reason)
		}
		_ = p.Conn.Close(websocket.StatusNormalClosure, "bye")
		deadline := time.Now().Add(10 * time.Second)
		for err = admin.SetProgress(ctx, ada, id, progress); err != nil; err = admin.SetProgress(ctx, ada, id, progress) {
			if code, _ := e2etest.Status(err); code != http.StatusConflict || time.Now().After(deadline) {
				t.Fatalf("progress once Ada left: %v; want it saved within 10 s", err)
			}
			time.Sleep(50 * time.Millisecond)
		}
	})

	t.Run("refusals", func(t *testing.T) {
		gone := s.Session(t, "cyd")
		s.MustStatus(s.Call("DELETE", "/api/sessions/current", gone, nil), http.StatusNoContent)
		expired := s.Session(t, "dee")
		if _, err := s.DB.Exec(
			context.Background(),
			`UPDATE sessions SET expires_at = now() - interval '1 minute' WHERE account_id = (SELECT id FROM accounts WHERE username = 'dee')`,
		); err != nil {
			t.Fatal(err)
		}
		calls := map[string]func(token, id string) error{
			"GET character":  func(token, id string) error { _, err := admin.Character(ctx, token, id); return err },
			"PUT progress":   func(token, id string) error { return admin.SetProgress(ctx, token, id, progress) },
			"POST waypoints": func(token, id string) error { return admin.FindWaypoints(ctx, token, id, []string{"oakshade"}) },
			"PUT enhancement": func(token, id string) error {
				return admin.RaiseEnhancement(ctx, token, id, adminapi.Enhancement{Item: uuidv7.NewString(), Level: 1})
			},
			"POST gold": func(token, id string) error {
				return admin.GrantGold(ctx, token, id, adminapi.GoldGrant{Key: uuidv7.NewString(), Amount: 5})
			},
			"POST pieces": func(token, id string) error {
				_, err := admin.UnlockPieces(ctx, token, id, []string{"helm_silver"})
				return err
			},
			"GET items": func(token, id string) error { _, err := admin.Items(ctx, token, id); return err },
			"POST a grant": func(token, id string) error {
				return admin.Grant(
					ctx,
					token,
					id,
					adminapi.Grant{Key: uuidv7.NewString(), Template: "red_potion", Quantity: 1},
				)
			},
		}
		for call, do := range calls {
			for _, c := range []struct {
				name, token, id string
				status          int
				reason          string
			}{
				{"another account's character", bob, id, http.StatusNotFound, "character_not_found"},
				{"no session", "", id, http.StatusUnauthorized, "unauthenticated"},
				{"a forged token", "forged", id, http.StatusUnauthorized, "unauthenticated"},
				{"a session logged out", gone, id, http.StatusUnauthorized, "unauthenticated"},
				{"a session expired", expired, id, http.StatusUnauthorized, "unauthenticated"},
				{"a bad id", ada, "not-an-id", http.StatusBadRequest, "bad_id"},
			} {
				if code, reason := e2etest.Status(do(c.token, c.id)); code != c.status || reason != c.reason {
					t.Errorf("%s, %s: %d %s; want %d %s", call, c.name, code, reason, c.status, c.reason)
				}
			}
		}
		err := admin.Grant(ctx, ada, id, adminapi.Grant{Key: "not a uuid", Template: "red_potion", Quantity: 1})
		if code, reason := e2etest.Status(err); code != http.StatusBadRequest || reason != "bad_body" {
			t.Errorf("a grant under a bad key: %v; want 400 bad_body", err)
		}
	})
}

// unlock is UnlockPieces for its error alone.
func unlock(ctx context.Context, admin adminapi.Client, token, id string, ids []string) error {
	_, err := admin.UnlockPieces(ctx, token, id, ids)
	return err
}

// The admin API listens only when the config enables it.
func TestTheAdminAPIIsOffUnlessEnabled(t *testing.T) {
	t.Parallel()
	s := e2etest.NewStackBuilt(
		t,
		e2etest.GameData(t),
		func(ctx context.Context, h *host.Host, cfg config.Config) error {
			cfg.Admin.Enabled = false
			return dependencies.Build(ctx, h, cfg)
		},
	)
	if conn, err := net.DialTimeout("tcp", s.Cfg.Admin.Addr, time.Second); err == nil {
		conn.Close()
		t.Fatalf("something listens on the admin address %s", s.Cfg.Admin.Addr)
	}
}

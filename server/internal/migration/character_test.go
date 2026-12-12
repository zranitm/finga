package migration_test

import (
	"context"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"

	"finga/internal/migration"
	"finga/pkg/dbx"
	"finga/pkg/pgtest"
	"finga/pkg/uuidv7"
)

// A checkpoint moves updated_at every 30 s, so no index may hold it, or no save could be a HOT update.
func TestTheAccountIndexOrdersByCreation(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	rows, err := pool.Query(ctx, `SELECT indexname, indexdef FROM pg_indexes WHERE tablename = 'characters'`)
	if err != nil {
		t.Fatal(err)
	}
	defs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) ([2]string, error) {
		var d [2]string
		return d, row.Scan(&d[0], &d[1])
	})
	if err != nil {
		t.Fatal(err)
	}
	byAccount := false
	for _, d := range defs {
		if strings.Contains(d[1], "updated_at") {
			t.Errorf("%s holds updated_at: %s", d[0], d[1])
		}
		byAccount = byAccount || d[0] == "characters_by_account" && strings.HasSuffix(d[1], "(account_id, created_at)")
	}
	if !byAccount {
		t.Fatalf("no characters_by_account on (account_id, created_at) among %v", defs)
	}
}

// A character's stat columns hold the points spent, never negative, and it starts with its free reset.
func TestPointsAreNeverNegative(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	insert := func(name string, str, unspent int) error {
		_, err := pool.Exec(
			ctx,
			`INSERT INTO characters (id, account_id, name, class, level, exp, str_points, dex_points, int_points, agi_points, vit_points, unspent_points, hp, map_id, pos_x, pos_y, created_at, updated_at)
			VALUES ($1, $1, $2, 'warrior', 3, 0, $3, 0, 0, 0, 0, $4, 184, 'town', 416, 608, now(), now())`,
			uuidv7.New(),
			name,
			str,
			unspent,
		)
		return err
	}
	if err := insert("Ayla", 5, 5); err != nil {
		t.Fatal(err)
	}
	var used bool
	if err := pool.QueryRow(ctx, `SELECT free_reset_used FROM characters WHERE name = 'Ayla'`).
		Scan(&used); err != nil ||
		used {
		t.Fatalf("free_reset_used %v, %v; want false", used, err)
	}
	for _, c := range []struct{ str, unspent int }{{-1, 0}, {0, -1}} {
		if err := insert(
			"Robin",
			c.str,
			c.unspent,
		); err == nil ||
			!strings.Contains(err.Error(), "points_not_negative") {
			t.Fatalf("points %+v stored: %v", c, err)
		}
	}
}

func TestSkillPointsAreNeverNegative(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	id := uuidv7.New()
	if _, err := pool.Exec(
		ctx,
		`INSERT INTO characters (id, account_id, name, class, level, exp, str_points, dex_points, int_points, agi_points, vit_points, unspent_points, hp, map_id, pos_x, pos_y, created_at, updated_at)
		VALUES ($1, $1, 'Ayla', 'beginner', 3, 0, 0, 0, 0, 0, 0, 0, 135, 'town', 416, 608, now(), now())`,
		id,
	); err != nil {
		t.Fatal(err)
	}
	var unspent int
	if err := pool.QueryRow(ctx, `SELECT unspent_skill_points FROM characters WHERE id = $1`, id).
		Scan(&unspent); err != nil ||
		unspent != 0 {
		t.Fatalf("unspent_skill_points %d, %v; want 0", unspent, err)
	}
	if _, err := pool.Exec(
		ctx,
		`UPDATE characters SET unspent_skill_points = -1 WHERE id = $1`,
		id,
	); err == nil ||
		!strings.Contains(err.Error(), "skill_points_not_negative") {
		t.Fatalf("unspent skill points below 0 stored: %v", err)
	}
	if _, err := pool.Exec(
		ctx,
		`INSERT INTO character_skills (character_id, skill_id, points, created_at, updated_at) VALUES ($1, 'strike', 0, now(), now())`,
		id,
	); err == nil {
		t.Fatal("a skill with no points stored")
	}
}

func TestASkillBarHasEightKeys(t *testing.T) {
	ctx := context.Background()
	pool := cluster.DB(t)
	if err := pgtest.Migrations(migration.FS, migration.Table)(ctx, pool); err != nil {
		t.Fatal(err)
	}
	id := uuidv7.New()
	if _, err := pool.Exec(
		ctx,
		`INSERT INTO characters (id, account_id, name, class, level, exp, str_points, dex_points, int_points, agi_points, vit_points, unspent_points, hp, map_id, pos_x, pos_y, created_at, updated_at)
		VALUES ($1, $1, 'Ayla', 'beginner', 3, 0, 0, 0, 0, 0, 0, 0, 135, 'town', 416, 608, now(), now())`,
		id,
	); err != nil {
		t.Fatal(err)
	}
	var bar []string
	if err := pool.QueryRow(ctx, `SELECT skill_bar FROM characters WHERE id = $1`, id).
		Scan(&bar); err != nil || len(bar) != 8 ||
		strings.Join(bar, "") != "" {
		t.Fatalf("skill_bar %q, %v; want eight empty keys", bar, err)
	}
	if _, err := pool.Exec(
		ctx,
		`UPDATE characters SET skill_bar = '{strike,"","","","",""}' WHERE id = $1`,
		id,
	); err == nil ||
		!strings.Contains(err.Error(), "skill_bar_eight_keys") {
		t.Fatalf("a skill bar of one key stored: %v", err)
	}
}

// B6's eight keys: a bar saved with six keeps its skills where they were, the two new keys empty.
func TestASixKeyBarGainsTwoEmptyKeys(t *testing.T) {
	ctx := context.Background()
	pool := cluster.DB(t)
	before := fstest.MapFS{}
	files, err := fs.Glob(migration.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f < "00011" {
			data, err := fs.ReadFile(migration.FS, f)
			if err != nil {
				t.Fatal(err)
			}
			before[f] = &fstest.MapFile{Data: data}
		}
	}
	if _, err := dbx.Migrate(ctx, pool, before, migration.Table); err != nil {
		t.Fatal(err)
	}
	id := uuidv7.New()
	if _, err := pool.Exec(
		ctx,
		`INSERT INTO characters (id, account_id, name, class, level, exp, str_points, dex_points, int_points, agi_points, vit_points, unspent_points, hp, map_id, pos_x, pos_y, skill_bar, created_at, updated_at)
		VALUES ($1, $1, 'Ayla', 'beginner', 3, 0, 0, 0, 0, 0, 0, 0, 135, 'town', 416, 608, '{strike,"","","","",spark}', now(), now())`,
		id,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := dbx.Migrate(ctx, pool, migration.FS, migration.Table); err != nil {
		t.Fatal(err)
	}
	var bar []string
	if err := pool.QueryRow(ctx, `SELECT skill_bar FROM characters WHERE id = $1`, id).
		Scan(&bar); err != nil ||
		!slices.Equal(bar, []string{"strike", "", "", "", "", "spark", "", ""}) {
		t.Fatalf("skill_bar %q, %v; want its six then two empty keys", bar, err)
	}
}

// A character starts with no energy and never holds less; its most is game data, which a later max can raise.
func TestEnergyStartsAtNoneAndNeverBelow(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	id := uuidv7.New()
	if _, err := pool.Exec(
		ctx,
		`INSERT INTO characters (id, account_id, name, class, level, exp, str_points, dex_points, int_points, agi_points, vit_points, unspent_points, hp, map_id, pos_x, pos_y, created_at, updated_at)
		VALUES ($1, $1, 'Ayla', 'beginner', 3, 0, 0, 0, 0, 0, 0, 0, 135, 'town', 416, 608, now(), now())`,
		id,
	); err != nil {
		t.Fatal(err)
	}
	var energy int
	if err := pool.QueryRow(ctx, `SELECT energy FROM characters WHERE id = $1`, id).
		Scan(&energy); err != nil ||
		energy != 0 {
		t.Fatalf("energy %d, %v; want none at the start", energy, err)
	}
	if _, err := pool.Exec(
		ctx,
		`UPDATE characters SET energy = -1 WHERE id = $1`,
		id,
	); err == nil ||
		!strings.Contains(err.Error(), "energy_not_negative") {
		t.Errorf("energy -1 stored: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE characters SET energy = 12 WHERE id = $1`, id); err != nil {
		t.Fatalf("energy 12, as a raised max would let it be: %v", err)
	}
}

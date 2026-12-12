package dbx_test

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"finga/pkg/dbx"
)

// twoFiles is a migration set in goose's format, as a module embeds it.
var twoFiles = fstest.MapFS{
	"00001_first.sql": {
		Data: []byte("-- +goose Up\nCREATE TABLE first (id int PRIMARY KEY);\n-- +goose Down\nDROP TABLE first;\n"),
	},
	"00002_second.sql": {
		Data: []byte("-- +goose Up\nCREATE TABLE second (id int PRIMARY KEY);\n-- +goose Down\nDROP TABLE second;\n"),
	},
}

func TestMigrate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := cluster.DB(t)

	t.Run("applies every file to an empty database", func(t *testing.T) {
		n, err := dbx.Migrate(ctx, pool, twoFiles)
		if err != nil {
			t.Fatal(err)
		}
		if n != 2 || !exists(t, pool, "first") || !exists(t, pool, "second") {
			t.Fatalf("applied %d", n)
		}
	})
	t.Run("a second run applies nothing", func(t *testing.T) {
		n, err := dbx.Migrate(ctx, pool, twoFiles)
		if err != nil || n != 0 {
			t.Fatalf("applied %d, err %v", n, err)
		}
	})
	t.Run("the versions are in goose's own table", func(t *testing.T) {
		var latest int64
		if err := pool.QueryRow(ctx, `SELECT max(version_id) FROM goose_db_version`).
			Scan(&latest); err != nil ||
			latest != 2 {
			t.Fatalf("latest version %d, err %v", latest, err)
		}
	})
	t.Run("a failing file is reported", func(t *testing.T) {
		bad := fstest.MapFS{"00001_bad.sql": {Data: []byte("-- +goose Up\nCREATE TABL oops;\n-- +goose Down\n")}}
		if _, err := dbx.Migrate(ctx, cluster.DB(t), bad); err == nil {
			t.Fatal("no error")
		}
	})
}

func exists(t *testing.T, pool *pgxpool.Pool, table string) bool {
	t.Helper()
	var ok bool
	if err := pool.QueryRow(context.Background(), `SELECT to_regclass($1) IS NOT NULL`, table).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

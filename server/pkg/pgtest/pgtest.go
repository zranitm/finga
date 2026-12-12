// Package pgtest gives each test a fresh Postgres database cloned from a migrated template.
package pgtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cenkalti/backoff/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"finga/pkg/dbx"
)

const (
	// EnvURL names a server to use instead of a container; its user needs CREATEDB.
	EnvURL = "PGTEST_URL"

	image          = "postgres:17-alpine"
	templateName   = "pgtest_template"
	adminDB        = "postgres"
	poolConns      = 4
	maxConnections = "500" // parallel tests each hold a few pools on their own database
)

// MigrateFunc prepares the template database; nil leaves it empty.
type MigrateFunc func(ctx context.Context, pool *pgxpool.Pool) error

// Migrations applies a goose sequence, as cmd/migrate applies the server's.
func Migrations(fsys fs.FS, table string) MigrateFunc {
	return func(ctx context.Context, pool *pgxpool.Pool) error {
		_, err := dbx.Migrate(ctx, pool, fsys, table)
		return err
	}
}

// Server is a Postgres in a container: a package's own, or one a whole run shares through cmd/tools/pgtest and PGTEST_URL.
type Server struct {
	container *postgres.PostgresContainer
	URL       string
}

// StartServer starts a server pgtest can use: its user creates databases, and it takes the connections parallel tests hold.
func StartServer(ctx context.Context) (*Server, error) {
	container, err := startContainer(ctx)
	if err != nil {
		return nil, fmt.Errorf("pgtest: start container: %w", err)
	}
	raw, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		_ = testcontainers.TerminateContainer(container)
		return nil, fmt.Errorf("pgtest: connection string: %w", err)
	}
	return &Server{container: container, URL: raw}, nil
}

// Close stops and removes the server's container.
func (s *Server) Close() error { return testcontainers.TerminateContainer(s.container) }

// Cluster is one Postgres server with a prepared template database.
type Cluster struct {
	server *Server // nil when PGTEST_URL is used
	base   *url.URL
	admin  *pgxpool.Pool
	seq    atomic.Int64
	run    string // random per Start, so parallel packages never collide
}

// Start brings up the server and migrates the template database; Close releases everything.
func Start(ctx context.Context, migrate MigrateFunc) (*Cluster, error) {
	c := &Cluster{run: randomHex(4)}
	if err := c.connect(ctx); err != nil {
		return nil, err
	}
	if err := c.prepareTemplate(ctx, migrate); err != nil {
		_ = c.Close(ctx)
		return nil, err
	}
	return c, nil
}

func (c *Cluster) connect(ctx context.Context) error {
	raw := os.Getenv(EnvURL)
	if raw == "" {
		server, err := StartServer(ctx)
		if err != nil {
			return err
		}
		c.server, raw = server, server.URL
	}
	base, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("pgtest: %s: %w", EnvURL, err)
	}
	c.base = base
	c.admin, err = pgxpool.New(ctx, c.urlFor(adminDB))
	if err != nil {
		return fmt.Errorf("pgtest: connect: %w", err)
	}
	if err := c.admin.Ping(ctx); err != nil {
		return fmt.Errorf("pgtest: ping: %w", err)
	}
	return nil
}

func (c *Cluster) prepareTemplate(ctx context.Context, migrate MigrateFunc) error {
	tmpl := c.templateName()
	if _, err := c.admin.Exec(ctx, `DROP DATABASE IF EXISTS `+quote(tmpl)+` WITH (FORCE)`); err != nil {
		return fmt.Errorf("pgtest: drop old template: %w", err)
	}
	if _, err := c.admin.Exec(ctx, `CREATE DATABASE `+quote(tmpl)); err != nil {
		return fmt.Errorf("pgtest: create template: %w", err)
	}
	if migrate == nil {
		return nil
	}
	pool, err := pgxpool.New(ctx, c.urlFor(tmpl))
	if err != nil {
		return fmt.Errorf("pgtest: connect to template: %w", err)
	}
	defer pool.Close() // CREATE DATABASE ... TEMPLATE needs no open connections to it
	if err := migrate(ctx, pool); err != nil {
		return fmt.Errorf("pgtest: migrate template: %w", err)
	}
	return nil
}

// DB returns a pool on a fresh copy of the template, closed and dropped when t ends.
func (c *Cluster) DB(t testing.TB) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	name := fmt.Sprintf("pgtest_%s_%d", c.run, c.seq.Add(1))
	if _, err := c.admin.Exec(ctx, `CREATE DATABASE `+quote(name)+` TEMPLATE `+quote(c.templateName())); err != nil {
		t.Fatalf("pgtest: create database: %v", err)
	}
	cfg, err := pgxpool.ParseConfig(c.urlFor(name))
	if err != nil {
		t.Fatalf("pgtest: %v", err)
	}
	cfg.MaxConns = poolConns
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pgtest: connect: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = c.admin.Exec(ctx, `DROP DATABASE IF EXISTS `+quote(name)+` WITH (FORCE)`)
	})
	return pool
}

// URL is a fresh database's connection URL, dropped when t ends.
func (c *Cluster) URL(t testing.TB) string {
	t.Helper()
	pool := c.DB(t)
	return c.urlFor(pool.Config().ConnConfig.Database)
}

// Close drops the template, closes the admin pool, and stops the container.
func (c *Cluster) Close(ctx context.Context) error {
	var errs []string
	if c.admin != nil {
		if _, err := c.admin.Exec(ctx, `DROP DATABASE IF EXISTS `+quote(c.templateName())+` WITH (FORCE)`); err != nil {
			errs = append(errs, err.Error())
		}
		c.admin.Close()
	}
	if c.server != nil {
		if err := c.server.Close(); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("pgtest: close: %s", strings.Join(errs, "; "))
	}
	return nil
}

func (c *Cluster) templateName() string { return templateName + "_" + c.run }

func (c *Cluster) urlFor(db string) string {
	u := *c.base
	u.Path = "/" + db
	return u.String()
}

func quote(ident string) string {
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

const (
	startBackoff = 500 * time.Millisecond
	startWait    = 10 * time.Second // a start takes 1-3 s; testcontainers would wait a minute for a port Docker Desktop never maps
	startBudget  = 3 * time.Minute  // Docker Desktop has gone over a minute without mapping a port
)

// startContainer pulls the image if Docker lacks it, then retries starts of startWait each for startBudget: concurrent starts fail transiently on Windows, and Docker Desktop at times never maps a port.
func startContainer(ctx context.Context) (*postgres.PostgresContainer, error) {
	if err := pullIfMissing(ctx, image); err != nil {
		return nil, err
	}
	return backoff.Retry(
		ctx,
		func() (*postgres.PostgresContainer, error) {
			tryCtx, cancel := context.WithTimeout(
				ctx,
				startWait,
			) // bounds the reaper's wait for its port too, which takes no timeout of its own
			defer cancel()
			c, err := postgres.Run(tryCtx, image,
				postgres.WithDatabase(adminDB), postgres.WithUsername("pgtest"), postgres.WithPassword("pgtest"),
				testcontainers.WithCmdArgs("-c", "max_connections="+maxConnections),
				postgres.BasicWaitStrategies())
			if err != nil {
				return nil, errors.Join(
					err,
					testcontainers.TerminateContainer(c),
				) // a try that ran out of time leaves its container
			}
			return c, nil
		},
		backoff.WithBackOff(
			&backoff.ExponentialBackOff{
				InitialInterval:     startBackoff,
				RandomizationFactor: backoff.DefaultRandomizationFactor,
				Multiplier:          2,
				MaxInterval:         4 * startBackoff,
			},
		),
		backoff.WithMaxElapsedTime(startBudget),
	)
}

// pullIfMissing pulls img unless Docker has it, so a start's wait never covers a pull: Postgres's takes 9 s on CI.
func pullIfMissing(ctx context.Context, img string) error {
	p, err := testcontainers.NewDockerProvider()
	if err != nil {
		return fmt.Errorf("docker: %w", err)
	}
	defer func() { _ = p.Close() }()
	if _, err := p.Client().ImageInspect(ctx, img); err == nil {
		return nil
	}
	if err := p.PullImage(ctx, img); err != nil {
		return fmt.Errorf("pull %s: %w", img, err)
	}
	return nil
}

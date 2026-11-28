// Package dbtest gives database-backed tests a migrated, private schema.
//
// Postgres has no t.TempDir() equivalent, so isolation is a schema per test:
// create one, point search_path at it, migrate into it, drop it on cleanup.
// When TEST_DATABASE_URL is unset, tests skip unless TEST_REQUIRE_DB=1
// (or the deprecated REQUIRE_DB flag is nonempty).
package dbtest

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/17xande-dev/goevent/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

// calls counts how many pools each test has asked for, so a second call gets a
// schema of its own.
//
// Without this, two Pool calls in one test derive the same schema name and the
// second silently drops and recreates the first one's tables — the first pool
// stays open and working, against an empty database, and whatever it had written
// is gone. That is a genuinely baffling failure to debug, and it has happened
// once already.
var calls sync.Map // test name -> *atomic.Int64

// Pool returns a private schema with all embedded migrations applied.
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := EmptyPool(t)
	if err := db.Migrate(t.Context(), pool, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return pool
}

// EmptyPool provides an empty private schema for testing the migration runner.
func EmptyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	required := os.Getenv("TEST_REQUIRE_DB")
	if required != "" && required != "1" {
		t.Fatal("TEST_REQUIRE_DB must be 1 or unset")
	}
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		// A missing database must not make the gate look green.
		if required == "1" {
			t.Fatal("TEST_DATABASE_URL not set, and TEST_REQUIRE_DB=1")
		}
		if os.Getenv("REQUIRE_DB") != "" {
			t.Fatal("TEST_DATABASE_URL not set, and REQUIRE_DB is set")
		}
		t.Skip("TEST_DATABASE_URL not set; skipping database tests")
	}

	ctx := t.Context()
	schema := "test_" + sanitize(t.Name())
	counter, _ := calls.LoadOrStore(t.Name(), new(atomic.Int64))
	if n := counter.(*atomic.Int64).Add(1); n > 1 {
		schema = fmt.Sprintf("%s_%d", schema, n)
	}

	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer admin.Close()
	if _, err := admin.Exec(ctx, fmt.Sprintf("DROP SCHEMA IF EXISTS %s CASCADE; CREATE SCHEMA %s", schema, schema)); err != nil {
		t.Fatalf("create schema %s: %v", schema, err)
	}

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	// public stays on the path after the test's own schema, so anything installed
	// into it (an extension's operators, say) resolves. No migration installs one
	// today; the schema's own objects are found first.
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ", public"

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect with search_path: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		// The test's context is already cancelled by now, so cleanup gets its
		// own — otherwise the schema leaks and the next run collides with it.
		ctx := context.WithoutCancel(ctx)
		cleanup, err := pgxpool.New(ctx, url)
		if err != nil {
			t.Logf("cleanup connect: %v", err)
			return
		}
		defer cleanup.Close()
		if _, err := cleanup.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Logf("drop schema %s: %v", schema, err)
		}
	})

	return pool
}

func sanitize(name string) string {
	out := make([]rune, 0, len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			out = append(out, r)
		case r >= 'A' && r <= 'Z':
			out = append(out, r+('a'-'A'))
		default:
			out = append(out, '_')
		}
	}
	return string(out)
}

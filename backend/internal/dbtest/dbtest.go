// Package dbtest gives tests a migrated connection pool on the LOCAL test
// database. It never touches Neon: a Neon URL fails the test immediately
// (see docs/architecture.md, "Neon free-tier budget").
//
// Database:  TEST_DATABASE_URL, default the docker-compose eneba_test database.
// No server: the test is skipped, unless REQUIRE_DB=1 (CI), where it fails.
package dbtest

import (
	"context"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eneba-marketplace/backend/internal/config"
	"eneba-marketplace/backend/internal/db"
)

const defaultURL = "postgres://eneba:eneba@localhost:5432/eneba_test?sslmode=disable"

var (
	once    sync.Once
	pool    *pgxpool.Pool
	openErr error
)

// Pool returns the shared, migrated pool for this test binary.
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		url = defaultURL
	}
	if config.IsRemoteNeon(url) {
		t.Fatal("TEST_DATABASE_URL points at Neon; tests must run against a local or CI Postgres")
	}

	once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		pool, openErr = db.NewPool(ctx, url)
		if openErr == nil {
			openErr = db.Migrate(ctx, pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
		}
	})
	if openErr != nil {
		if os.Getenv("REQUIRE_DB") == "1" {
			t.Fatalf("test database unavailable: %v", openErr)
		}
		t.Skipf("test database unavailable (run `docker compose up -d db`): %v", openErr)
	}
	return pool
}

// Tx returns a transaction that is rolled back when the test ends, so tests
// leave no data behind and don't interfere with each other.
func Tx(t testing.TB) pgx.Tx {
	t.Helper()
	tx, err := Pool(t).Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

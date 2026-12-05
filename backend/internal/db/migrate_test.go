package db_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"eneba-marketplace/backend/internal/dbtest"
	"eneba-marketplace/backend/migrations"
)

// TestMigrationsRollBackCleanly runs every migration up, all the way down and
// up again on a throwaway database. After the rollback nothing the migrations
// created may remain, and the second Up must produce the same schema.
func TestMigrationsRollBackCleanly(t *testing.T) {
	ctx := context.Background()
	admin := dbtest.Pool(t)

	name := fmt.Sprintf("eneba_migtest_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	cfg := admin.Config().Copy()
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop database: %v", err)
		}
	})

	sqlDB := stdlib.OpenDBFromPool(pool)
	t.Cleanup(func() { sqlDB.Close() })
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up: %v", err)
	}
	afterUp := snapshot(t, pool)
	if len(afterUp.objects) == 0 {
		t.Fatal("snapshot after Up is empty")
	}
	if !slices.Contains(afterUp.settings, "pg_trgm.word_similarity_threshold=0.3") {
		t.Fatalf("database setting missing after Up: %v", afterUp.settings)
	}

	if _, err := provider.DownTo(ctx, 0); err != nil {
		t.Fatalf("down: %v", err)
	}
	afterDown := snapshot(t, pool)
	if len(afterDown.objects) > 0 {
		t.Errorf("left behind after rollback:\n  %s", strings.Join(afterDown.objects, "\n  "))
	}
	if len(afterDown.settings) > 0 {
		t.Errorf("database settings left behind after rollback: %v", afterDown.settings)
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("second up: %v", err)
	}
	if again := snapshot(t, pool); !slices.Equal(afterUp.objects, again.objects) {
		t.Errorf("schema after down+up differs from first up")
	}
}

type schemaSnapshot struct {
	objects  []string // tables, columns, indexes, constraints, triggers, functions, types
	settings []string // ALTER DATABASE … SET values
}

func snapshot(t *testing.T, pool *pgxpool.Pool) schemaSnapshot {
	t.Helper()
	ctx := context.Background()
	var s schemaSnapshot
	collect := func(dst *[]string, query string) {
		rows, err := pool.Query(ctx, query)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				t.Fatal(err)
			}
			*dst = append(*dst, v)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	// goose's own bookkeeping table is expected to stay.
	collect(&s.objects, `
		SELECT 'column ' || table_name || '.' || column_name || ' ' || data_type || ' ' || is_nullable
		FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name <> 'goose_db_version'
		UNION ALL
		SELECT 'index ' || indexdef FROM pg_indexes
		WHERE schemaname = 'public' AND tablename <> 'goose_db_version'
		UNION ALL
		SELECT 'constraint ' || conrelid::regclass || ' ' || pg_get_constraintdef(oid) FROM pg_constraint
		WHERE connamespace = 'public'::regnamespace AND conrelid <> 'goose_db_version'::regclass
		UNION ALL
		SELECT 'trigger ' || tgname FROM pg_trigger WHERE NOT tgisinternal
		UNION ALL
		SELECT 'function ' || p.oid::regprocedure FROM pg_proc p
		WHERE p.pronamespace = 'public'::regnamespace
		  AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = p.oid AND d.deptype = 'e')
		UNION ALL
		SELECT 'type ' || typname FROM pg_type
		WHERE typnamespace = 'public'::regnamespace AND typtype IN ('e', 'd', 'c') AND typrelid = 0
		  AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = pg_type.oid AND d.deptype = 'e')
		ORDER BY 1`)
	collect(&s.settings, `
		SELECT unnest(setconfig) FROM pg_db_role_setting
		WHERE setdatabase = (SELECT oid FROM pg_database WHERE datname = current_database())
		ORDER BY 1`)
	return s
}

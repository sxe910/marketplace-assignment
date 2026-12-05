package db_test

import (
	"context"
	"testing"
	"time"

	"eneba-marketplace/backend/internal/db"
	"eneba-marketplace/backend/internal/dbtest"
	"eneba-marketplace/backend/internal/search"
)

func TestUserEmailIsCaseInsensitive(t *testing.T) {
	ctx := context.Background()
	q := db.New(dbtest.Tx(t))

	created, err := q.CreateUser(ctx, db.CreateUserParams{Email: "Case@Example.com", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := q.GetUserByEmail(ctx, "case@example.COM")
	if err != nil {
		t.Fatalf("lookup with different case: %v", err)
	}
	if got.ID != created.ID {
		t.Fatalf("found user %d, want %d", got.ID, created.ID)
	}
}

func TestDuplicateEmailIsUniqueViolation(t *testing.T) {
	ctx := context.Background()
	tx := dbtest.Tx(t)
	q := db.New(tx)

	if _, err := q.CreateUser(ctx, db.CreateUserParams{Email: "dup@example.com", PasswordHash: "x"}); err != nil {
		t.Fatal(err)
	}
	_, err := q.CreateUser(ctx, db.CreateUserParams{Email: "DUP@example.com", PasswordHash: "y"})
	if !db.IsUniqueViolation(err, db.ConstraintUsersEmail) {
		t.Fatalf("want unique violation on %s, got %v", db.ConstraintUsersEmail, err)
	}
	if db.IsUniqueViolation(err, "some_other_constraint") {
		t.Fatal("matched the wrong constraint name")
	}
}

// The typo search relies on the database-level threshold set by the
// migration, and on pool connections being opened after it (Migrate resets
// the pool).
func TestWordSimilarityOperatorFindsTypos(t *testing.T) {
	ctx := context.Background()
	tx := dbtest.Tx(t)

	var threshold string
	if err := tx.QueryRow(ctx, `SHOW pg_trgm.word_similarity_threshold`).Scan(&threshold); err != nil {
		t.Fatal(err)
	}
	if threshold != "0.3" {
		t.Fatalf("pg_trgm.word_similarity_threshold = %s, want 0.3", threshold)
	}

	name := "The Witcher 3: Wild Hunt GOG.COM Key GLOBAL"
	_, err := tx.Exec(ctx, `
		WITH p AS (INSERT INTO platforms (slug, name) VALUES ('test-pf', 'Test') RETURNING id),
		     r AS (INSERT INTO regions (slug, name) VALUES ('test-rg', 'Test') RETURNING id)
		INSERT INTO products (slug, name, name_normalized, type, platform_id, region_id)
		SELECT 'test-witcher', $1, $2, 'game', p.id, r.id FROM p, r`, name, search.Normalize(name))
	if err != nil {
		t.Fatal(err)
	}

	for _, q := range []string{"witcer", "witcher 3", "wild hnt"} {
		var found bool
		err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM products WHERE slug = 'test-witcher' AND $1 <% name_normalized)`,
			search.Normalize(q)).Scan(&found)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			t.Errorf("%q did not match %q", q, name)
		}
	}
}

func TestOrdersUpdatedAtIsSetByTrigger(t *testing.T) {
	ctx := context.Background()
	tx := dbtest.Tx(t)

	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	var updated time.Time
	err := tx.QueryRow(ctx, `
		WITH u AS (INSERT INTO users (email, password_hash) VALUES ('trigger@example.com', 'x') RETURNING id),
		     o AS (INSERT INTO orders (user_id, total_cents, idempotency_key, expires_at, updated_at)
		           SELECT id, 100, 'k1', now() + interval '15 minutes', $1 FROM u RETURNING id)
		SELECT id::text FROM o`, old).Scan(new(string))
	if err != nil {
		t.Fatal(err)
	}
	err = tx.QueryRow(ctx,
		`UPDATE orders SET status = 'paid' WHERE idempotency_key = 'k1' RETURNING updated_at`).Scan(&updated)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.After(old) {
		t.Fatalf("updated_at = %v, trigger did not bump it", updated)
	}
}

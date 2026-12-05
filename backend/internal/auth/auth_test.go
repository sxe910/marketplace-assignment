package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"eneba-marketplace/backend/internal/db"
	"eneba-marketplace/backend/internal/dbtest"
	"eneba-marketplace/backend/internal/httpx"
)

// Cheap parameters keep the suite fast; production uses DefaultParams.
var testParams = Params{MemoryKiB: 1024, Time: 1, Threads: 1, SaltLen: 16, KeyLen: 32}

func TestHashAndVerify(t *testing.T) {
	h := NewHasher(testParams, 2)
	ctx := context.Background()
	hash, err := h.Hash(ctx, "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=1024,t=1,p=1$") {
		t.Fatalf("not a PHC argon2id string: %s", hash)
	}
	if ok, err := h.Verify(ctx, "correct horse battery", hash); err != nil || !ok {
		t.Fatalf("right password: ok=%v err=%v", ok, err)
	}
	if ok, _ := h.Verify(ctx, "wrong", hash); ok {
		t.Fatal("wrong password accepted")
	}
	again, _ := h.Hash(ctx, "correct horse battery")
	if again == hash {
		t.Fatal("same hash twice: salt not random")
	}
}

func TestVerifyUsesParamsStoredInHash(t *testing.T) {
	ctx := context.Background()
	old, _ := NewHasher(testParams, 1).Hash(ctx, "password123")
	// A hasher with different (e.g. raised) params still verifies old hashes.
	newer := NewHasher(Params{MemoryKiB: 2048, Time: 2, Threads: 1, SaltLen: 16, KeyLen: 32}, 1)
	if ok, err := newer.Verify(ctx, "password123", old); err != nil || !ok {
		t.Fatalf("old hash: ok=%v err=%v", ok, err)
	}
}

func TestVerifyRejectsMalformedHashes(t *testing.T) {
	h := NewHasher(testParams, 1)
	for _, bad := range []string{
		"", "plain", "$2a$10$bcrypthashhere",
		"$argon2id$v=19$m=999999999,t=1,p=1$c2FsdA$aGFzaGhhc2hoYXNoaGFzaA", // absurd memory
		"$argon2i$v=19$m=1024,t=1,p=1$c2FsdA$aGFzaGhhc2hoYXNoaGFzaA",       // not argon2id
	} {
		if _, err := h.Verify(context.Background(), "x", bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestDefaultParamsMeetOWASPMinimum(t *testing.T) {
	if DefaultParams.MemoryKiB < 19*1024 || DefaultParams.Time < 2 {
		t.Fatalf("DefaultParams %+v below OWASP's argon2id minimum (19 MiB, t=2)", DefaultParams)
	}
}

func TestTokens(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tk := NewTokens(secret)
	tok, err := tk.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := tk.Parse(tok); err != nil || id != 42 {
		t.Fatalf("parse: id=%d err=%v", id, err)
	}

	if _, err := NewTokens([]byte("another-secret-another-secret-xx")).Parse(tok); err == nil {
		t.Error("token from another secret accepted")
	}

	expired := NewTokens(secret)
	expired.now = func() time.Time { return time.Now().Add(-25 * time.Hour) }
	old, _ := expired.Issue(42)
	if _, err := tk.Parse(old); err == nil {
		t.Error("expired token accepted")
	}

	// "alg: none" must never be accepted.
	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.RegisteredClaims{
		Issuer: issuer, Subject: "42", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := tk.Parse(none); err == nil {
		t.Error("unsigned token accepted")
	}
}

func status(err error) int {
	var he *httpx.Error
	if errors.As(err, &he) {
		return he.Status
	}
	return 0
}

func TestRegisterAndLogin(t *testing.T) {
	ctx := context.Background()
	svc, err := NewService(db.New(dbtest.Tx(t)), NewHasher(testParams, 2), NewTokens([]byte("0123456789abcdef0123456789abcdef")))
	if err != nil {
		t.Fatal(err)
	}

	s, err := svc.Register(ctx, "  Player@Example.com ", "hunter2hunter2")
	if err != nil {
		t.Fatal(err)
	}
	if s.Token == "" || s.User.Email != "Player@Example.com" {
		t.Fatalf("session %+v", s)
	}
	if _, err := svc.Register(ctx, "new@example.com", "short"); status(err) != http.StatusUnprocessableEntity {
		t.Fatalf("short password: %v, want 422", err)
	}
	for _, bad := range []string{"no-at-sign", "Name <a@b.com>", "a@localhost"} {
		if _, err := svc.Register(ctx, bad, "long-enough-pw"); status(err) != http.StatusUnprocessableEntity {
			t.Errorf("email %q: %v, want 422", bad, err)
		}
	}

	if _, err := svc.Login(ctx, "player@example.com", "hunter2hunter2"); err != nil {
		t.Fatalf("login with other-case email: %v", err)
	}
	if _, err := svc.Login(ctx, "player@example.com", "wrong-password"); status(err) != http.StatusUnauthorized {
		t.Fatalf("wrong password: %v, want 401", err)
	}
	if _, err := svc.Login(ctx, "nobody@example.com", "whatever-pw"); status(err) != http.StatusUnauthorized {
		t.Fatalf("unknown email: %v, want 401 (same as wrong password)", err)
	}

	// Last: the unique violation aborts the test's transaction.
	if _, err := svc.Register(ctx, "player@example.COM", "another-password"); status(err) != http.StatusConflict {
		t.Fatalf("duplicate email (other case): %v, want 409", err)
	}
}

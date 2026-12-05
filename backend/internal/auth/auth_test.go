package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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

// Every hash gets its own random salt, even for the same password, so equal
// passwords never produce equal hashes and one cracked hash or precomputed
// table doesn't carry over to another account.
func TestSaltsAreRandomPerHash(t *testing.T) {
	h := NewHasher(testParams, 4)
	ctx := context.Background()
	salts := map[string]bool{}
	for range 50 {
		hash, err := h.Hash(ctx, "same-password-for-everyone")
		if err != nil {
			t.Fatal(err)
		}
		_, salt, _, err := decodeHash(hash)
		if err != nil {
			t.Fatal(err)
		}
		if len(salt) != testParams.SaltLen {
			t.Fatalf("salt is %d bytes, want %d", len(salt), testParams.SaltLen)
		}
		if salts[string(salt)] {
			t.Fatal("salt repeated across hashes")
		}
		salts[string(salt)] = true
	}
	if DefaultParams.SaltLen < 16 {
		t.Fatalf("DefaultParams.SaltLen = %d, want at least 16 bytes", DefaultParams.SaltLen)
	}
}

func TestTokenRejectsTamperedAndForeignTokens(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tk := NewTokens(secret)
	future := time.Now().Add(time.Hour)
	valid := jwt.RegisteredClaims{
		Issuer: issuer, Audience: jwt.ClaimStrings{audience}, Subject: "42",
		IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(future),
	}
	sign := func(m jwt.SigningMethod, c jwt.RegisteredClaims) string {
		s, err := jwt.NewWithClaims(m, c).SignedString(secret)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if _, err := tk.Parse(sign(jwt.SigningMethodHS256, valid)); err != nil {
		t.Fatalf("control token rejected: %v", err)
	}

	with := func(f func(*jwt.RegisteredClaims)) jwt.RegisteredClaims { c := valid; f(&c); return c }
	good := sign(jwt.SigningMethodHS256, valid)
	parts := strings.Split(good, ".")
	cases := map[string]string{
		"other HMAC alg, same secret": sign(jwt.SigningMethodHS512, valid),
		"wrong issuer":                sign(jwt.SigningMethodHS256, with(func(c *jwt.RegisteredClaims) { c.Issuer = "someone-else" })),
		"wrong audience":              sign(jwt.SigningMethodHS256, with(func(c *jwt.RegisteredClaims) { c.Audience = jwt.ClaimStrings{"other-api"} })),
		"no audience":                 sign(jwt.SigningMethodHS256, with(func(c *jwt.RegisteredClaims) { c.Audience = nil })),
		"no expiry":                   sign(jwt.SigningMethodHS256, with(func(c *jwt.RegisteredClaims) { c.ExpiresAt = nil })),
		"issued in the future":        sign(jwt.SigningMethodHS256, with(func(c *jwt.RegisteredClaims) { c.IssuedAt = jwt.NewNumericDate(future) })),
		"non-numeric subject":         sign(jwt.SigningMethodHS256, with(func(c *jwt.RegisteredClaims) { c.Subject = "admin" })),
		"zero subject":                sign(jwt.SigningMethodHS256, with(func(c *jwt.RegisteredClaims) { c.Subject = "0" })),
		// Payload swapped for another user's, signature kept.
		"tampered payload": parts[0] + "." + strings.Split(sign(jwt.SigningMethodHS256,
			with(func(c *jwt.RegisteredClaims) { c.Subject = "1" })), ".")[1] + "." + parts[2],
		"stripped signature": parts[0] + "." + parts[1] + ".",
		"oversized":          good + strings.Repeat("A", maxTokenLen),
		"garbage":            "not.a.jwt",
	}
	for name, tok := range cases {
		if _, err := tk.Parse(tok); err == nil {
			t.Errorf("%s: accepted", name)
		}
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

// Guesses for one account are limited however many IPs they come from, and
// unknown emails are limited exactly like real ones (a 429 reveals nothing).
func TestLoginIsLimitedPerEmail(t *testing.T) {
	svc, err := NewService(db.New(dbtest.Tx(t)), NewHasher(testParams, 2), NewTokens([]byte("0123456789abcdef0123456789abcdef")))
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(svc)
	login := func(email string) int {
		body := `{"email":"` + email + `","password":"wrong-password"}`
		rec := httptest.NewRecorder()
		h.Login(rec, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(body)))
		return rec.Code
	}
	for _, email := range []string{"ghost@example.com", "Other.Ghost@example.com"} {
		for i := range LoginsPerEmail {
			if c := login(email); c != http.StatusUnauthorized {
				t.Fatalf("%s attempt %d: %d, want 401", email, i+1, c)
			}
		}
		// Case doesn't open a new bucket (emails are case-insensitive).
		if c := login(strings.ToUpper(email)); c != http.StatusTooManyRequests {
			t.Fatalf("%s over the limit: %d, want 429", email, c)
		}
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

	// Every failed login is the identical error: no hint about which part
	// was wrong, or whether the account exists.
	_, wrongPW := svc.Login(ctx, "player@example.com", "wrong-password")
	for name, try := range map[string][2]string{
		"unknown email":      {"nobody@example.com", "whatever-pw"},
		"malformed email":    {"not-an-email", "whatever-pw"},
		"empty password":     {"player@example.com", ""},
		"oversized password": {"player@example.com", strings.Repeat("x", 1<<20)},
	} {
		_, err := svc.Login(ctx, try[0], try[1])
		if err == nil || err.Error() != wrongPW.Error() {
			t.Errorf("%s: %v, want exactly %v", name, err, wrongPW)
		}
	}
	if msg := wrongPW.Error(); !strings.Contains(msg, "email or password") {
		t.Errorf("login error %q should name both fields generically", msg)
	}

	// Last: the unique violation aborts the test's transaction.
	_, err = svc.Register(ctx, "player@example.COM", "another-password")
	if status(err) != http.StatusConflict {
		t.Fatalf("duplicate email (other case): %v, want 409", err)
	}
	if msg := strings.ToLower(err.Error()); strings.Contains(msg, "exists") || strings.Contains(msg, "taken") {
		t.Errorf("registration error %q confirms the email is registered", msg)
	}
}

package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

func limited(hops, n int) http.Handler {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	return clientIP(hops)(limitByIP(n, time.Minute)(ok))
}

func send(h http.Handler, remote, xff string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.RemoteAddr = remote
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	for _, hdr := range []string{"X-Real-IP", "True-Client-IP"} {
		req.Header.Set(hdr, xff) // headers the old RealIP trusted
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// An attacker sending a different fake X-Forwarded-For with every request
// must still hit the limit: spoofed headers must not mint fresh buckets.
func TestSpoofedForwardedForDoesNotBypassLimit(t *testing.T) {
	for _, hops := range []int{0, 1} {
		h := limited(hops, 3)
		var got []int
		for i := range 6 {
			fake := fmt.Sprintf("10.0.0.%d", i)
			xff := fake // no proxy: the whole header is the attacker's
			if hops == 1 {
				// Behind one proxy: attacker's fake entry, then the real
				// client IP the proxy appended.
				xff = fake + ", 203.0.113.7"
			}
			got = append(got, send(h, "198.51.100.1:5555", xff).Code)
		}
		want := []int{204, 204, 204, 429, 429, 429}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("hops=%d: statuses %v, want %v", hops, got, want)
		}
	}
}

// The chain Render delivered in production (2026-12-10): a client-written
// entry, then the client IP Cloudflare recorded, the Cloudflare edge Render's
// load balancer recorded, and Render's internal proxy. With hops=3 the client
// IP is picked, and changing the edge or internal hop (they vary per
// request) does not mint new buckets.
func TestRenderChainPicksClientIP(t *testing.T) {
	var ip string
	h := clientIP(3)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		ip = middleware.GetClientIP(r.Context())
	}))
	send(h, "10.25.115.217:1", "203.0.113.7,192.0.2.44, 104.23.124.48, 10.25.115.217")
	if ip != "192.0.2.44" {
		t.Fatalf("client IP = %q, want 192.0.2.44", ip)
	}

	l := limited(3, 2)
	var got []int
	for i := range 4 {
		xff := fmt.Sprintf("10.0.0.%d, 192.0.2.44, 104.23.124.%d, 10.25.115.%d", i, i, i)
		got = append(got, send(l, "10.25.115.1:1", xff).Code)
	}
	if want := []int{204, 204, 429, 429}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("statuses %v, want %v", got, want)
	}
}

func TestDistinctClientsGetSeparateBuckets(t *testing.T) {
	h := limited(1, 1)
	if c := send(h, "198.51.100.1:1", "203.0.113.1").Code; c != 204 {
		t.Fatalf("client 1: %d", c)
	}
	if c := send(h, "198.51.100.1:1", "203.0.113.2").Code; c != 204 {
		t.Fatalf("client 2 behind the same proxy was limited: %d", c)
	}
}

func TestRateLimitedResponseIsJSONWithRetryAfter(t *testing.T) {
	h := limited(0, 1)
	send(h, "198.51.100.9:1", "")
	rec := send(h, "198.51.100.9:1", "")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("no Retry-After header")
	}
	var body struct{ Error struct{ Code string } }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Code != "rate_limited" {
		t.Errorf("body %q: want the JSON error shape with code rate_limited", rec.Body.String())
	}
}

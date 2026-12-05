package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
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

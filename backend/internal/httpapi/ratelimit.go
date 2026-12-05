package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"

	"eneba-marketplace/backend/internal/auth"
	"eneba-marketplace/backend/internal/httpx"
)

// clientIP resolves the client's IP once, for rate limiting and logs.
//
// hops = 0: the TCP peer is the client (local development, no proxy).
// hops > 0: read X-Forwarded-For right to left and take the entry added by
// the outermost of our own proxies. Entries further left were written by the
// client: trusting them (as chi's old RealIP did) lets an attacker send a
// fresh fake IP with every request and never hit a per-IP limit.
func clientIP(hops int) func(http.Handler) http.Handler {
	if hops == 0 {
		return middleware.ClientIPFromRemoteAddr
	}
	return middleware.ClientIPFromXFFTrustedProxies(hops)
}

// limitByIP limits requests per client IP (IPv6 per /64, which one client
// usually controls in full). If the IP can't be resolved, all such requests
// share one bucket: stricter, never looser.
func limitByIP(n int, every time.Duration) func(http.Handler) http.Handler {
	return httprate.LimitBy(n, every, func(r *http.Request) (string, error) {
		return "ip:" + httprate.CanonicalizeIP(middleware.GetClientIP(r.Context())), nil
	}, httprate.WithLimitHandler(httpx.RateLimited))
}

// limitByUser limits requests per signed-in account, wherever they come from.
// Mount it behind auth.Require.
func limitByUser(n int, every time.Duration) func(http.Handler) http.Handler {
	return httprate.LimitBy(n, every, func(r *http.Request) (string, error) {
		return "user:" + strconv.FormatInt(auth.MustUserID(r.Context()), 10), nil
	}, httprate.WithLimitHandler(httpx.RateLimited))
}

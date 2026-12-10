package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"eneba-marketplace/backend/internal/httpx"
)

// requestLogger logs one structured line per request.
func requestLogger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			start := time.Now()
			next.ServeHTTP(ww, r)
			if r.URL.Path == "/healthz" {
				return
			}
			log.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"duration_ms", time.Since(start).Milliseconds(),
				"ip", middleware.GetClientIP(r.Context()),
				"xff", forwardedFor(r),
				"request_id", middleware.GetReqID(r.Context()),
			)
		})
	}
}

// forwardedFor returns the raw X-Forwarded-For chain, so the logs show which
// entry "ip" came from and TRUSTED_PROXY_HOPS can be checked against the
// host's real proxy chain. Capped: the client controls its left end.
func forwardedFor(r *http.Request) string {
	const maxLen = 256
	xff := strings.Join(r.Header.Values("X-Forwarded-For"), ", ")
	if len(xff) > maxLen {
		xff = xff[:maxLen] + "…"
	}
	return xff
}

// recoverer turns a panic into a JSON 500 and logs the stack.
func recoverer(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					if rec == http.ErrAbortHandler {
						panic(rec)
					}
					log.Error("panic", "err", fmt.Sprint(rec), "stack", string(debug.Stack()),
						"request_id", middleware.GetReqID(r.Context()))
					httpx.WriteError(w, r, httpx.NewError(http.StatusInternalServerError, "internal", "something went wrong"))
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

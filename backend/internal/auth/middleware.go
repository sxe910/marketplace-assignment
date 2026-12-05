package auth

import (
	"context"
	"net/http"
	"strings"

	"eneba-marketplace/backend/internal/httpx"
)

type ctxKey struct{}

var errUnauthorized = httpx.NewError(http.StatusUnauthorized, "unauthorized", "sign in to continue")

// Require rejects requests without a valid bearer token (401) and puts the
// user id in the request context.
func Require(tokens *Tokens) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || raw == "" {
				httpx.WriteError(w, r, errUnauthorized)
				return
			}
			id, err := tokens.Parse(strings.TrimSpace(raw))
			if err != nil {
				httpx.WriteError(w, r, errUnauthorized)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
		})
	}
}

// UserID returns the authenticated user's id, if Require ran.
func UserID(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(ctxKey{}).(int64)
	return id, ok
}

// MustUserID is for handlers mounted behind Require.
func MustUserID(ctx context.Context) int64 {
	id, ok := UserID(ctx)
	if !ok {
		panic("auth.MustUserID: handler is not behind auth.Require")
	}
	return id
}

// WithUserID is for tests.
func WithUserID(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// Package httpx has the JSON helpers every handler uses, so all responses
// and errors have the same shape:
//
//	{"error": {"code": "not_found", "message": "product not found"}}
package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
)

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

// Error is an error that maps to an HTTP status. Services return these for
// expected failures; anything else becomes a 500 with a generic message.
type Error struct {
	Status int
	ErrorBody
}

func (e *Error) Error() string { return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message) }

func NewError(status int, code, message string) *Error {
	return &Error{Status: status, ErrorBody: ErrorBody{Code: code, Message: message}}
}

func BadRequest(msg string) *Error { return NewError(http.StatusBadRequest, "bad_request", msg) }
func NotFound(msg string) *Error   { return NewError(http.StatusNotFound, "not_found", msg) }

// ErrRateLimited is the 429 every rate limiter answers with. The limiter
// sets Retry-After.
var ErrRateLimited = NewError(http.StatusTooManyRequests, "rate_limited", "too many requests, try again later")

// RateLimited writes ErrRateLimited; use it as httprate's limit handler so
// a 429 has the same JSON shape as every other error.
func RateLimited(w http.ResponseWriter, r *http.Request) { WriteError(w, r, ErrRateLimited) }

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// WriteError writes err as JSON. Unknown errors are logged and hidden.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var he *Error
	if !errors.As(err, &he) {
		slog.ErrorContext(r.Context(), "unhandled error", "err", err, "path", r.URL.Path)
		he = NewError(http.StatusInternalServerError, "internal", "something went wrong")
	}
	WriteJSON(w, he.Status, map[string]any{"error": he.ErrorBody})
}

// DecodeJSON reads a JSON body of at most 1 MiB and rejects unknown fields.
func DecodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return BadRequest("invalid JSON body: " + err.Error())
	}
	return nil
}

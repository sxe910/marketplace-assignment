// Package payment models a card payment provider. Checkout talks to the
// Gateway interface; results arrive later as HMAC-signed webhook events, the
// way real providers (Stripe, Adyen…) report them.
package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type Request struct {
	// The provider returns the same payment for the same key instead of
	// charging again (Stripe's Idempotency-Key). Checkout passes the order
	// id, so racing pay requests for one order make one charge.
	IdempotencyKey string
	OrderID        uuid.UUID
	AmountCents    int32
	Currency       string
	CardNumber     string
	Expiry         string // MM/YY
	CVC            string
}

type Payment struct {
	Ref    string
	Status string // always "processing": the outcome comes by webhook
}

type Gateway interface {
	CreatePayment(ctx context.Context, req Request) (Payment, error)
}

// ErrInvalidCard is a card the provider rejects outright (bad number, expiry
// or CVC), before any payment exists. Declines come later, by webhook.
var ErrInvalidCard = errors.New("invalid card details")

const (
	EventSucceeded = "payment.succeeded"
	EventFailed    = "payment.failed"
)

type Event struct {
	ID      string    `json:"id"`
	Type    string    `json:"type"`
	Created int64     `json:"created"`
	Data    EventData `json:"data"`
}

type EventData struct {
	PaymentRef    string `json:"payment_ref"`
	OrderID       string `json:"order_id"`
	AmountCents   int32  `json:"amount_cents"`
	Currency      string `json:"currency"`
	FailureReason string `json:"failure_reason,omitempty"`
}

// SignatureHeader carries "t=<unix seconds>,v1=<hex HMAC-SHA256>", where the
// HMAC covers "<t>.<raw body>". Signing the timestamp lets the receiver
// reject old, replayed deliveries.
const SignatureHeader = "Webhook-Signature"

// SignatureTolerance is how old a signed delivery may be.
const SignatureTolerance = 5 * time.Minute

func Sign(secret []byte, t time.Time, body []byte) string {
	ts := strconv.FormatInt(t.Unix(), 10)
	return "t=" + ts + ",v1=" + mac(secret, ts, body)
}

func mac(secret []byte, ts string, body []byte) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(ts))
	m.Write([]byte("."))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

var ErrBadSignature = errors.New("invalid webhook signature")

// Verify checks the signature header against the raw body, in constant time.
func Verify(secret []byte, header string, body []byte, now time.Time) error {
	var ts, sig string
	for _, part := range strings.Split(header, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch k {
		case "t":
			ts = v
		case "v1":
			sig = v
		}
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || sig == "" {
		return ErrBadSignature
	}
	if age := now.Sub(time.Unix(unix, 0)); age > SignatureTolerance || age < -SignatureTolerance {
		return fmt.Errorf("%w: timestamp outside tolerance", ErrBadSignature)
	}
	if !hmac.Equal([]byte(sig), []byte(mac(secret, ts, body))) {
		return ErrBadSignature
	}
	return nil
}

// Luhn reports whether a card number's check digit is valid.
func Luhn(number string) bool {
	if len(number) < 12 {
		return false
	}
	sum := 0
	for i := range len(number) {
		c := number[len(number)-1-i]
		if c < '0' || c > '9' {
			return false
		}
		d := int(c - '0')
		if i%2 == 1 {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return sum%10 == 0
}

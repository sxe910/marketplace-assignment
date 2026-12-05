package payment

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSignAndVerify(t *testing.T) {
	secret := []byte("s3cret")
	body := []byte(`{"id":"evt_1"}`)
	now := time.Unix(1_700_000_000, 0)
	h := Sign(secret, now, body)

	if err := Verify(secret, h, body, now.Add(time.Minute)); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	if Verify(secret, h, []byte(`{"id":"evt_2"}`), now) == nil {
		t.Fatal("tampered body accepted")
	}
	if Verify([]byte("other"), h, body, now) == nil {
		t.Fatal("wrong secret accepted")
	}
	if Verify(secret, h, body, now.Add(SignatureTolerance+time.Second)) == nil {
		t.Fatal("stale delivery accepted (replay)")
	}
	if Verify(secret, "garbage", body, now) == nil {
		t.Fatal("malformed header accepted")
	}
}

func TestLuhn(t *testing.T) {
	for _, n := range []string{CardSuccess, CardDeclined, CardInsufficientFunds} {
		if !Luhn(n) {
			t.Errorf("test card %s fails Luhn", n)
		}
	}
	if Luhn("4242424242424241") {
		t.Error("bad check digit accepted")
	}
}

func TestSimulatedGatewayDeliversSignedEvent(t *testing.T) {
	secret := []byte("s3cret")
	got := make(chan Event, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if err := Verify(secret, r.Header.Get(SignatureHeader), body, time.Now()); err != nil {
			t.Errorf("signature: %v", err)
		}
		var ev Event
		_ = json.Unmarshal(body, &ev)
		got <- ev
	}))
	defer srv.Close()

	g := NewSimulatedGateway(secret, srv.URL, 10*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer g.Close()

	order := uuid.New()
	p, err := g.CreatePayment(context.Background(), Request{
		OrderID: order, AmountCents: 1999, Currency: "EUR", CardNumber: CardDeclined, Expiry: "12/99", CVC: "123",
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-got:
		if ev.Type != EventFailed || ev.Data.PaymentRef != p.Ref || ev.Data.OrderID != order.String() ||
			ev.Data.FailureReason != "Card declined" || ev.Data.AmountCents != 1999 {
			t.Fatalf("unexpected event %+v", ev)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no webhook delivered")
	}
}

func TestSimulatedGatewayIsIdempotent(t *testing.T) {
	g := NewSimulatedGateway(nil, "http://unused", time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer g.Close()
	req := Request{IdempotencyKey: "order:1", OrderID: uuid.New(), AmountCents: 100, Currency: "EUR",
		CardNumber: CardSuccess, Expiry: "12/99", CVC: "123"}

	refs := make(chan string, 20)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := g.CreatePayment(context.Background(), req)
			if err != nil {
				t.Error(err)
			}
			refs <- p.Ref
		}()
	}
	wg.Wait()
	close(refs)
	seen := map[string]bool{}
	for r := range refs {
		seen[r] = true
	}
	if len(seen) != 1 {
		t.Fatalf("one key made %d payments, want 1", len(seen))
	}

	req.IdempotencyKey = "order:2"
	p2, _ := g.CreatePayment(context.Background(), req)
	if seen[p2.Ref] {
		t.Fatal("a different key returned the same payment")
	}
}

func TestSimulatedGatewayRejectsBadCards(t *testing.T) {
	g := NewSimulatedGateway(nil, "http://unused", time.Hour, slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer g.Close()
	for _, req := range []Request{
		{CardNumber: "4242424242424241", Expiry: "12/99", CVC: "123"}, // Luhn
		{CardNumber: CardSuccess, Expiry: "13/99", CVC: "123"},        // month
		{CardNumber: CardSuccess, Expiry: "01/20", CVC: "123"},        // expired
		{CardNumber: CardSuccess, Expiry: "12/99", CVC: "12"},         // CVC
	} {
		if _, err := g.CreatePayment(context.Background(), req); !errors.Is(err, ErrInvalidCard) {
			t.Errorf("%+v: got %v, want ErrInvalidCard", req, err)
		}
	}
}

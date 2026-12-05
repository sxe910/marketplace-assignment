package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Test cards, as with real providers' test modes.
const (
	CardSuccess           = "4242424242424242"
	CardDeclined          = "4000000000000002"
	CardInsufficientFunds = "4000000000009995"
)

func outcome(card string) (eventType, reason string) {
	switch card {
	case CardSuccess:
		return EventSucceeded, ""
	case CardDeclined:
		return EventFailed, "Card declined"
	case CardInsufficientFunds:
		return EventFailed, "Insufficient funds"
	default:
		return EventFailed, "Card not supported in test mode; use a test card"
	}
}

// SimulatedGateway accepts a payment at once and reports the result a moment
// later by POSTing a signed event to the webhook URL, like a real provider.
// The webhook is the API's own endpoint, so delivery stays inside the one
// process: no extra service and no polling (see the Neon budget in the plan).
type SimulatedGateway struct {
	secret     []byte
	webhookURL string
	delay      time.Duration
	client     *http.Client
	log        *slog.Logger
	now        func() time.Time

	ctx    context.Context // cancelled on shutdown
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu   sync.Mutex
	seen map[string]seenPayment // idempotency key → payment
}

type seenPayment struct {
	p  Payment
	at time.Time
}

// idempotencyTTL is how long a key is remembered; far longer than any order's
// reservation, after which a repeat can't happen.
const idempotencyTTL = 24 * time.Hour

func NewSimulatedGateway(secret []byte, webhookURL string, delay time.Duration, log *slog.Logger) *SimulatedGateway {
	ctx, cancel := context.WithCancel(context.Background())
	return &SimulatedGateway{
		secret: secret, webhookURL: webhookURL, delay: delay, log: log, now: time.Now,
		client: &http.Client{Timeout: 10 * time.Second},
		ctx:    ctx, cancel: cancel,
		seen: map[string]seenPayment{},
	}
}

var expiryRe = regexp.MustCompile(`^(0[1-9]|1[0-2])/(\d{2})$`)
var cvcRe = regexp.MustCompile(`^\d{3,4}$`)

func (g *SimulatedGateway) CreatePayment(_ context.Context, req Request) (Payment, error) {
	if len(req.CardNumber) != 16 || !Luhn(req.CardNumber) {
		return Payment{}, fmt.Errorf("%w: card number", ErrInvalidCard)
	}
	m := expiryRe.FindStringSubmatch(req.Expiry)
	if m == nil {
		return Payment{}, fmt.Errorf("%w: expiry must be MM/YY", ErrInvalidCard)
	}
	var month, year int
	fmt.Sscanf(m[1], "%d", &month)
	fmt.Sscanf(m[2], "%d", &year)
	// valid through the end of its month
	if !time.Date(2000+year, time.Month(month)+1, 1, 0, 0, 0, 0, time.UTC).After(g.now()) {
		return Payment{}, fmt.Errorf("%w: card has expired", ErrInvalidCard)
	}
	if !cvcRe.MatchString(req.CVC) {
		return Payment{}, fmt.Errorf("%w: CVC", ErrInvalidCard)
	}

	// The lock is held through creation, so two requests with one key can't
	// both miss the map and both charge.
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	for k, s := range g.seen {
		if now.Sub(s.at) > idempotencyTTL {
			delete(g.seen, k)
		}
	}
	if req.IdempotencyKey != "" {
		if s, ok := g.seen[req.IdempotencyKey]; ok {
			return s.p, nil
		}
	}

	ref := "pay_" + uuid.NewString()
	typ, reason := outcome(req.CardNumber)
	ev := Event{
		ID:   "evt_" + uuid.NewString(),
		Type: typ,
		Data: EventData{
			PaymentRef: ref, OrderID: req.OrderID.String(),
			AmountCents: req.AmountCents, Currency: req.Currency, FailureReason: reason,
		},
	}
	g.wg.Add(1)
	go g.deliver(ev)
	p := Payment{Ref: ref, Status: "processing"}
	if req.IdempotencyKey != "" {
		g.seen[req.IdempotencyKey] = seenPayment{p: p, at: now}
	}
	return p, nil
}

// deliver waits, then POSTs the event, retrying failed deliveries. The same
// event id is sent each time, so the receiver must (and does) deduplicate.
func (g *SimulatedGateway) deliver(ev Event) {
	defer g.wg.Done()
	wait := g.delay
	for attempt := 1; attempt <= 4; attempt++ {
		select {
		case <-time.After(wait):
		case <-g.ctx.Done():
			return
		}
		ev.Created = g.now().Unix()
		body, _ := json.Marshal(ev)
		err := g.post(body)
		if err == nil {
			return
		}
		g.log.Warn("webhook delivery failed", "event", ev.ID, "attempt", attempt, "err", err)
		wait = time.Duration(attempt) * 2 * time.Second
	}
	g.log.Error("webhook delivery gave up", "event", ev.ID, "order", ev.Data.OrderID)
}

func (g *SimulatedGateway) post(body []byte) error {
	req, err := http.NewRequestWithContext(g.ctx, http.MethodPost, g.webhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(SignatureHeader, Sign(g.secret, g.now(), body))
	res, err := g.client.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("webhook returned %d", res.StatusCode)
	}
	return nil
}

// Close stops pending deliveries and waits for in-flight ones. An order whose
// event is dropped stays pending and expires, releasing its keys.
func (g *SimulatedGateway) Close() {
	g.cancel()
	g.wg.Wait()
}

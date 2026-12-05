package checkout

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"eneba-marketplace/backend/internal/dbtest"
	"eneba-marketplace/backend/internal/httpx"
	"eneba-marketplace/backend/internal/keys"
	"eneba-marketplace/backend/internal/payment"
)

// These tests commit real rows (concurrent buyers need separate connections,
// so a rolled-back transaction won't do). Every fixture uses a unique suffix
// and is deleted afterwards. Local/CI Postgres only: dbtest refuses Neon.

// fakeGateway honours idempotency keys like a real provider; n counts the
// charges it actually made.
type fakeGateway struct {
	mu   sync.Mutex
	reqs []payment.Request
	byKy map[string]payment.Payment
	n    int
}

func (g *fakeGateway) CreatePayment(_ context.Context, req payment.Request) (payment.Payment, error) {
	if req.CardNumber == "bad" {
		return payment.Payment{}, payment.ErrInvalidCard
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.reqs = append(g.reqs, req)
	if p, ok := g.byKy[req.IdempotencyKey]; ok && req.IdempotencyKey != "" {
		return p, nil
	}
	g.n++
	p := payment.Payment{Ref: fmt.Sprintf("pay_test_%d_%s", g.n, uuid.NewString()[:8]), Status: "processing"}
	if g.byKy == nil {
		g.byKy = map[string]payment.Payment{}
	}
	g.byKy[req.IdempotencyKey] = p
	return p, nil
}

type fixture struct {
	t       *testing.T
	pool    *pgxpool.Pool
	svc     *Service
	gateway *fakeGateway
	cipher  *keys.Cipher
	offerID int64
	codes   []string
	users   []int64
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// newFixture creates one product with one offer holding nKeys keys.
func newFixture(t *testing.T, nKeys int) *fixture {
	t.Helper()
	pool := dbtest.Pool(t)
	ctx := context.Background()
	cipher, err := keys.NewCipher([]byte("0123456789abcdef0123456789abcdef"))
	if err != nil {
		t.Fatal(err)
	}
	gw := &fakeGateway{}
	f := &fixture{t: t, pool: pool, cipher: cipher, gateway: gw, svc: NewService(pool, cipher, gw, quiet)}

	sfx := uuid.NewString()[:8]
	err = pool.QueryRow(ctx, `
		WITH pf AS (INSERT INTO platforms (slug, name) VALUES ('pf-'||$1, 'Test') RETURNING id),
		     rg AS (INSERT INTO regions (slug, name) VALUES ('rg-'||$1, 'Test') RETURNING id),
		     pr AS (INSERT INTO products (slug, name, name_normalized, type, platform_id, region_id)
		            SELECT 'p-'||$1, 'Test Game '||$1, 'test game '||$1, 'game', pf.id, rg.id FROM pf, rg RETURNING id),
		     se AS (INSERT INTO sellers (name, rating) VALUES ('seller-'||$1, 4.5) RETURNING id)
		INSERT INTO offers (product_id, seller_id, price_cents) SELECT pr.id, se.id, 1999 FROM pr, se
		RETURNING id`, sfx).Scan(&f.offerID)
	if err != nil {
		t.Fatal(err)
	}
	for i := range nKeys {
		code := fmt.Sprintf("TEST-%s-%02d", sfx, i)
		enc, err := cipher.Encrypt(code)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO license_keys (offer_id, code_encrypted) VALUES ($1, $2)`, f.offerID, enc); err != nil {
			t.Fatal(err)
		}
		f.codes = append(f.codes, code)
	}
	t.Cleanup(func() { f.cleanup(sfx) })
	return f
}

func (f *fixture) cleanup(sfx string) {
	ctx := context.Background()
	// Children before parents (foreign keys).
	steps := []struct {
		sql string
		arg any
	}{
		{`DELETE FROM payment_events WHERE order_id IN (SELECT id FROM orders WHERE user_id = ANY($1::bigint[]))`, f.users},
		{`DELETE FROM license_keys WHERE offer_id = $1`, f.offerID},
		{`DELETE FROM order_items WHERE order_id IN (SELECT id FROM orders WHERE user_id = ANY($1::bigint[]))`, f.users},
		{`DELETE FROM orders WHERE user_id = ANY($1::bigint[])`, f.users},
		{`DELETE FROM users WHERE id = ANY($1::bigint[])`, f.users},
		{`DELETE FROM offers WHERE id = $1`, f.offerID},
		{`DELETE FROM products WHERE slug = 'p-' || $1::text`, sfx},
		{`DELETE FROM sellers WHERE name = 'seller-' || $1::text`, sfx},
		{`DELETE FROM platforms WHERE slug = 'pf-' || $1::text`, sfx},
		{`DELETE FROM regions WHERE slug = 'rg-' || $1::text`, sfx},
	}
	for _, s := range steps {
		if _, err := f.pool.Exec(ctx, s.sql, s.arg); err != nil {
			f.t.Errorf("cleanup: %v", err)
		}
	}
}

func (f *fixture) user() int64 {
	f.t.Helper()
	var id int64
	err := f.pool.QueryRow(context.Background(),
		`INSERT INTO users (email, password_hash) VALUES ($1, 'x') RETURNING id`,
		uuid.NewString()+"@test.local").Scan(&id)
	if err != nil {
		f.t.Fatal(err)
	}
	f.users = append(f.users, id)
	return id
}

func (f *fixture) keyStatus() map[string]int {
	rows, err := f.pool.Query(context.Background(),
		`SELECT status, count(*) FROM license_keys WHERE offer_id = $1 GROUP BY status`, f.offerID)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var s string
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			f.t.Fatal(err)
		}
		out[s] = n
	}
	return out
}

func (f *fixture) order(user int64, qty int32) Order {
	f.t.Helper()
	o, created, err := f.svc.CreateOrder(context.Background(), user, uuid.NewString(), []ItemRequest{{OfferID: f.offerID, Quantity: qty}})
	if err != nil || !created {
		f.t.Fatalf("create order: created=%v err=%v", created, err)
	}
	return o
}

func (f *fixture) event(o Order, ref, typ, reason string) payment.Event {
	return payment.Event{ID: "evt_" + uuid.NewString(), Type: typ, Data: payment.EventData{
		PaymentRef: ref, OrderID: o.ID.String(), AmountCents: o.TotalCents, Currency: o.Currency, FailureReason: reason,
	}}
}

func (f *fixture) apply(ev payment.Event) string {
	f.t.Helper()
	raw, _ := json.Marshal(ev)
	res, err := f.svc.HandlePaymentEvent(context.Background(), ev, raw)
	if err != nil {
		f.t.Fatal(err)
	}
	return res
}

func (f *fixture) pay(user int64, o Order) string {
	f.t.Helper()
	res, err := f.svc.Pay(context.Background(), user, o.ID, PayRequest{CardNumber: payment.CardSuccess, Expiry: "12/99", CVC: "123"})
	if err != nil {
		f.t.Fatal(err)
	}
	return res.PaymentRef
}

func httpStatus(err error) int {
	var he *httpx.Error
	if errors.As(err, &he) {
		return he.Status
	}
	return 0
}

// ---------------------------------------------------------------------------

func TestConcurrentCheckoutNeverOversells(t *testing.T) {
	f := newFixture(t, 5)
	const buyers = 20
	users := make([]int64, buyers)
	for i := range users {
		users[i] = f.user()
	}

	var ok, conflict atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, u := range users {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _, err := f.svc.CreateOrder(context.Background(), u, uuid.NewString(), []ItemRequest{{OfferID: f.offerID, Quantity: 1}})
			switch {
			case err == nil:
				ok.Add(1)
			case httpStatus(err) == http.StatusConflict:
				conflict.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()

	if ok.Load() != 5 || conflict.Load() != buyers-5 {
		t.Fatalf("%d orders succeeded and %d got 409; want 5 and %d", ok.Load(), conflict.Load(), buyers-5)
	}
	// Every key reserved exactly once, each by a different order.
	var reserved, distinctOrders int
	err := f.pool.QueryRow(context.Background(),
		`SELECT count(*), count(DISTINCT order_id) FROM license_keys WHERE offer_id = $1 AND status = 'reserved'`,
		f.offerID).Scan(&reserved, &distinctOrders)
	if err != nil {
		t.Fatal(err)
	}
	if reserved != 5 || distinctOrders != 5 {
		t.Fatalf("reserved=%d distinct orders=%d, want 5 and 5", reserved, distinctOrders)
	}
}

func TestShortStockRollsBackAndReports(t *testing.T) {
	f := newFixture(t, 2)
	_, _, err := f.svc.CreateOrder(context.Background(), f.user(), uuid.NewString(), []ItemRequest{{OfferID: f.offerID, Quantity: 3}})
	var he *httpx.Error
	if !errors.As(err, &he) || he.Status != http.StatusConflict {
		t.Fatalf("want 409, got %v", err)
	}
	items := he.Details.(map[string]any)["items"].([]StockShortfall)
	if len(items) != 1 || items[0].Requested != 3 || items[0].Available != 2 {
		t.Fatalf("shortfall = %+v", items)
	}
	if s := f.keyStatus(); s["available"] != 2 {
		t.Fatalf("keys after a failed reservation: %v, want all available", s)
	}
}

func TestCreateOrderIsIdempotent(t *testing.T) {
	f := newFixture(t, 5)
	u := f.user()
	key := uuid.NewString()
	items := []ItemRequest{{OfferID: f.offerID, Quantity: 2}}

	first, created, err := f.svc.CreateOrder(context.Background(), u, key, items)
	if err != nil || !created {
		t.Fatalf("first: created=%v err=%v", created, err)
	}
	again, created, err := f.svc.CreateOrder(context.Background(), u, key, items)
	if err != nil || created {
		t.Fatalf("replay: created=%v err=%v", created, err)
	}
	if again.ID != first.ID {
		t.Fatalf("replay returned order %s, want %s", again.ID, first.ID)
	}
	if s := f.keyStatus(); s["reserved"] != 2 {
		t.Fatalf("keys: %v, want exactly 2 reserved", s)
	}
	if first.TotalCents != 2*1999 {
		t.Fatalf("total = %d, want priced from the database", first.TotalCents)
	}
}

func TestSuccessfulPaymentSellsAndRevealsKeys(t *testing.T) {
	f := newFixture(t, 3)
	u := f.user()
	o := f.order(u, 2)
	ref := f.pay(u, o)

	ev := f.event(o, ref, payment.EventSucceeded, "")
	if res := f.apply(ev); res != "paid" {
		t.Fatalf("result %q, want paid", res)
	}
	if res := f.apply(ev); res != "duplicate" {
		t.Fatalf("redelivered event: %q, want duplicate", res)
	}
	if s := f.keyStatus(); s["sold"] != 2 || s["available"] != 1 {
		t.Fatalf("keys: %v", s)
	}

	got, err := f.svc.GetOrder(context.Background(), u, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "paid" || got.PaidAt == nil || len(got.Items) != 1 || len(got.Items[0].Keys) != 2 {
		t.Fatalf("order = %+v", got)
	}
	if got.Items[0].LineTotalCents != 2*1999 || got.TotalCents != 2*1999 {
		t.Fatalf("line total %d, order total %d, want %d", got.Items[0].LineTotalCents, got.TotalCents, 2*1999)
	}
	for _, k := range got.Items[0].Keys {
		if k.Code != f.codes[0] && k.Code != f.codes[1] {
			t.Errorf("unexpected key code %q", k.Code)
		}
		if k.RevealedAt == nil {
			t.Error("revealed_at not set on first view")
		}
	}
}

func TestPendingOrderShowsNoKeysAndOthersGet404(t *testing.T) {
	f := newFixture(t, 1)
	owner, other := f.user(), f.user()
	o := f.order(owner, 1)

	got, err := f.svc.GetOrder(context.Background(), owner, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items[0].Keys) != 0 {
		t.Fatal("keys shown before payment")
	}
	if _, err := f.svc.GetOrder(context.Background(), other, o.ID); httpStatus(err) != http.StatusNotFound {
		t.Fatalf("other user's view: %v, want 404", err)
	}
	if _, err := f.svc.Pay(context.Background(), other, o.ID, PayRequest{CardNumber: payment.CardSuccess}); httpStatus(err) != http.StatusNotFound {
		t.Fatalf("other user's payment: %v, want 404", err)
	}
}

func TestDeclinedPaymentReleasesKeys(t *testing.T) {
	f := newFixture(t, 2)
	u := f.user()
	o := f.order(u, 2)
	ref := f.pay(u, o)

	if res := f.apply(f.event(o, ref, payment.EventFailed, "Card declined")); res != "failed" {
		t.Fatalf("result %q, want failed", res)
	}
	if s := f.keyStatus(); s["available"] != 2 {
		t.Fatalf("keys: %v, want all available again", s)
	}
	got, _ := f.svc.GetOrder(context.Background(), u, o.ID)
	if got.Status != "failed" || got.FailureReason == nil || *got.FailureReason != "Card declined" {
		t.Fatalf("order = %+v", got)
	}
	// A failed order can't be paid again; the buyer checks out anew.
	if _, err := f.svc.Pay(context.Background(), u, o.ID, PayRequest{CardNumber: payment.CardSuccess}); httpStatus(err) != http.StatusConflict {
		t.Fatalf("paying a failed order: %v, want 409", err)
	}
}

func TestPayIsIdempotentWhileProcessing(t *testing.T) {
	f := newFixture(t, 1)
	u := f.user()
	o := f.order(u, 1)
	first := f.pay(u, o)
	if second := f.pay(u, o); second != first {
		t.Fatalf("second pay gave ref %q, want %q", second, first)
	}
	if f.gateway.n != 1 {
		t.Fatalf("gateway charged %d times, want 1", f.gateway.n)
	}
}

func TestExpiredOrderReleasesKeysAndRejectsLatePayment(t *testing.T) {
	f := newFixture(t, 1)
	u := f.user()
	o := f.order(u, 1)
	ref := f.pay(u, o)

	// Jump past the reservation deadline.
	if _, err := f.pool.Exec(context.Background(),
		`UPDATE orders SET expires_at = now() - interval '1 second' WHERE id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.ReleaseExpired(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := f.keyStatus(); s["available"] != 1 {
		t.Fatalf("keys: %v, want released", s)
	}
	if res := f.apply(f.event(o, ref, payment.EventSucceeded, "")); res != "late_payment" {
		t.Fatalf("late payment result %q", res)
	}
	got, _ := f.svc.GetOrder(context.Background(), u, o.ID)
	if got.Status != "expired" {
		t.Fatalf("status %q, want expired", got.Status)
	}
	if s := f.keyStatus(); s["sold"] != 0 {
		t.Fatalf("keys: %v, a late payment must not sell keys", s)
	}
}

func TestWebhookIgnoresMismatchedPayments(t *testing.T) {
	f := newFixture(t, 1)
	u := f.user()
	o := f.order(u, 1)
	ref := f.pay(u, o)

	wrongRef := f.event(o, "pay_someone_else", payment.EventSucceeded, "")
	wrongAmount := f.event(o, ref, payment.EventSucceeded, "")
	wrongAmount.Data.AmountCents = 1
	for _, ev := range []payment.Event{wrongRef, wrongAmount} {
		if res := f.apply(ev); res != "ignored" {
			t.Fatalf("result %q, want ignored", res)
		}
	}
	got, _ := f.svc.GetOrder(context.Background(), u, o.ID)
	if got.Status != "pending" {
		t.Fatalf("status %q, want still pending", got.Status)
	}
}

// Many parallel pay requests for one order (double clicks, retries, several
// tabs) must produce exactly one charge, and all report the same payment.
func TestConcurrentPayChargesOnce(t *testing.T) {
	f := newFixture(t, 1)
	u := f.user()
	o := f.order(u, 1)

	const n = 10
	refs := make([]string, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			res, err := f.svc.Pay(context.Background(), u, o.ID, PayRequest{CardNumber: payment.CardSuccess, Expiry: "12/99", CVC: "123"})
			if err != nil {
				t.Errorf("pay %d: %v", i, err)
				return
			}
			refs[i] = res.PaymentRef
		}()
	}
	close(start)
	wg.Wait()

	if f.gateway.n != 1 {
		t.Fatalf("gateway charged %d times, want 1", f.gateway.n)
	}
	for i, r := range refs {
		if r != refs[0] {
			t.Fatalf("pay %d got ref %q, others %q", i, r, refs[0])
		}
	}
	for _, req := range f.gateway.reqs {
		if req.IdempotencyKey != "order:"+o.ID.String() {
			t.Fatalf("gateway request without the order's idempotency key: %q", req.IdempotencyKey)
		}
		if req.AmountCents != o.TotalCents {
			t.Fatalf("charged %d, order total %d", req.AmountCents, o.TotalCents)
		}
	}
}

// One account can't reserve stock without limit by opening orders it never
// pays, even with parallel requests.
func TestPendingOrdersAreCappedPerUser(t *testing.T) {
	f := newFixture(t, 10)
	u := f.user()

	var ok, capped atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _, err := f.svc.CreateOrder(context.Background(), u, uuid.NewString(), []ItemRequest{{OfferID: f.offerID, Quantity: 1}})
			var he *httpx.Error
			switch {
			case err == nil:
				ok.Add(1)
			case errors.As(err, &he) && he.Code == "too_many_pending_orders":
				capped.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if ok.Load() != MaxPendingOrders || capped.Load() != 8-MaxPendingOrders {
		t.Fatalf("%d placed, %d capped; want %d and %d", ok.Load(), capped.Load(), MaxPendingOrders, 8-MaxPendingOrders)
	}
	if s := f.keyStatus(); s["reserved"] != MaxPendingOrders {
		t.Fatalf("keys %v, want %d reserved", s, MaxPendingOrders)
	}
	// Another user isn't affected.
	f.order(f.user(), 1)
}

// A replay of an order's idempotency key is the same order, not a new one,
// even when the user is at the pending-order cap.
func TestIdempotentReplayAtPendingCap(t *testing.T) {
	f := newFixture(t, 5)
	u := f.user()
	for range MaxPendingOrders - 1 {
		f.order(u, 1)
	}
	key := uuid.NewString()
	items := []ItemRequest{{OfferID: f.offerID, Quantity: 1}}
	var ids [2]uuid.UUID
	var wg sync.WaitGroup
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o, _, err := f.svc.CreateOrder(context.Background(), u, key, items)
			if err != nil {
				t.Errorf("request %d: %v", i, err)
			}
			ids[i] = o.ID
		}()
	}
	wg.Wait()
	if ids[0] != ids[1] {
		t.Fatalf("same key gave orders %s and %s", ids[0], ids[1])
	}
}

func TestPaymentExtendsHoldAndRefusesNearExpiry(t *testing.T) {
	f := newFixture(t, 2)
	u := f.user()
	ctx := context.Background()

	// Too close to the deadline: no charge is attempted.
	late := f.order(u, 1)
	if _, err := f.pool.Exec(ctx, `UPDATE orders SET expires_at = now() + interval '5 seconds' WHERE id = $1`, late.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Pay(ctx, u, late.ID, PayRequest{CardNumber: payment.CardSuccess}); httpStatus(err) != http.StatusConflict {
		t.Fatalf("pay near expiry: %v, want 409", err)
	}
	if f.gateway.n != 0 {
		t.Fatal("charged an order about to expire")
	}

	// A submitted payment keeps the keys reserved while it processes.
	o := f.order(u, 1)
	if _, err := f.pool.Exec(ctx, `UPDATE orders SET expires_at = now() + interval '1 minute' WHERE id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	f.pay(u, o)
	var secs float64
	if err := f.pool.QueryRow(ctx, `SELECT extract(epoch FROM expires_at - now())::float8 FROM orders WHERE id = $1`, o.ID).Scan(&secs); err != nil {
		t.Fatal(err)
	}
	left := time.Duration(secs * float64(time.Second))
	if left < PaymentHold-time.Minute {
		t.Fatalf("hold after payment %v, want about %v", left, PaymentHold)
	}
}

// Every route that takes an order id answers another user's order exactly
// like a missing one, and never charges, reveals or changes it.
func TestOrdersAreOwnerOnly(t *testing.T) {
	f := newFixture(t, 2)
	owner, other := f.user(), f.user()
	o := f.order(owner, 1)
	ref := f.pay(owner, o)
	f.apply(f.event(o, ref, payment.EventSucceeded, ""))
	ctx := context.Background()

	_, errOther := f.svc.GetOrder(ctx, other, o.ID)
	_, errMissing := f.svc.GetOrder(ctx, other, uuid.New())
	if httpStatus(errOther) != http.StatusNotFound || errOther.Error() != errMissing.Error() {
		t.Fatalf("other's order: %v; missing order: %v; want identical 404s", errOther, errMissing)
	}
	if _, err := f.svc.Pay(ctx, other, o.ID, PayRequest{CardNumber: payment.CardSuccess}); httpStatus(err) != http.StatusNotFound {
		t.Fatalf("pay other's order: %v, want 404", err)
	}
	list, err := f.svc.ListOrders(ctx, other)
	if err != nil || len(list) != 0 {
		t.Fatalf("other's order list: %v %v, want empty", list, err)
	}
	// The other user's idempotency keys are their own: reusing the owner's
	// key must not return the owner's order.
	var ownerKey string
	if err := f.pool.QueryRow(ctx, `SELECT idempotency_key FROM orders WHERE id = $1`, o.ID).Scan(&ownerKey); err != nil {
		t.Fatal(err)
	}
	mine, _, err := f.svc.CreateOrder(ctx, other, ownerKey, []ItemRequest{{OfferID: f.offerID, Quantity: 1}})
	if err != nil || mine.ID == o.ID {
		t.Fatalf("reused key: order %s err %v, must be a new order", mine.ID, err)
	}
	var revealed int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM license_keys WHERE order_id = $1 AND revealed_at IS NOT NULL`, o.ID).Scan(&revealed); err != nil {
		t.Fatal(err)
	}
	if revealed != 0 {
		t.Fatal("another user's request marked the owner's keys revealed")
	}
}

// The client never sets a price: totals come from the database however the
// request is shaped (repeats merged, then capped).
func TestPriceAndQuantityIntegrity(t *testing.T) {
	f := newFixture(t, 10)
	u := f.user()
	ctx := context.Background()

	o, _, err := f.svc.CreateOrder(ctx, u, uuid.NewString(), []ItemRequest{
		{OfferID: f.offerID, Quantity: 2}, {OfferID: f.offerID, Quantity: 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Items) != 1 || o.Items[0].Quantity != 5 || o.TotalCents != 5*1999 || o.Items[0].UnitPriceCents != 1999 {
		t.Fatalf("order %+v: want one line of 5 at 1999", o)
	}
	// Splitting a quantity over repeated lines doesn't get past the cap.
	_, _, err = f.svc.CreateOrder(ctx, u, uuid.NewString(), []ItemRequest{
		{OfferID: f.offerID, Quantity: 6}, {OfferID: f.offerID, Quantity: 6},
	})
	if httpStatus(err) != http.StatusUnprocessableEntity {
		t.Fatalf("split over-cap quantity: %v, want 422", err)
	}
	// A price change after ordering doesn't change what this order costs.
	if _, err := f.pool.Exec(ctx, `UPDATE offers SET price_cents = 1 WHERE id = $1`, f.offerID); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.GetOrder(ctx, u, o.ID)
	if err != nil || got.TotalCents != 5*1999 {
		t.Fatalf("total after price change: %d %v", got.TotalCents, err)
	}
}

func TestValidation(t *testing.T) {
	f := newFixture(t, 1)
	u := f.user()
	ctx := context.Background()
	cases := []struct {
		key   string
		items []ItemRequest
		want  int
	}{
		{"short", []ItemRequest{{OfferID: f.offerID, Quantity: 1}}, http.StatusBadRequest},
		{uuid.NewString(), nil, http.StatusUnprocessableEntity},
		{uuid.NewString(), []ItemRequest{{OfferID: f.offerID, Quantity: 11}}, http.StatusUnprocessableEntity},
		{uuid.NewString(), []ItemRequest{{OfferID: f.offerID, Quantity: 0}}, http.StatusUnprocessableEntity},
		{uuid.NewString(), []ItemRequest{{OfferID: 999_999_999, Quantity: 1}}, http.StatusUnprocessableEntity},
	}
	for i, c := range cases {
		if _, _, err := f.svc.CreateOrder(ctx, u, c.key, c.items); httpStatus(err) != c.want {
			t.Errorf("case %d: got %v, want %d", i, err, c.want)
		}
	}
	o := f.order(u, 1)
	if _, err := f.svc.Pay(ctx, u, o.ID, PayRequest{CardNumber: "bad"}); httpStatus(err) != http.StatusUnprocessableEntity {
		t.Errorf("invalid card: %v, want 422", err)
	}

}

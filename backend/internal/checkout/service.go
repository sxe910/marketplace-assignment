// Package checkout places orders, reserves license keys, takes payments and
// reveals keys. Order states: pending → paid | failed | expired.
package checkout

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"eneba-marketplace/backend/internal/catalog"
	"eneba-marketplace/backend/internal/db"
	"eneba-marketplace/backend/internal/httpx"
	"eneba-marketplace/backend/internal/keys"
	"eneba-marketplace/backend/internal/payment"
)

const (
	ReservationHold = 15 * time.Minute
	// Once a payment is submitted the hold is extended to at least this, so
	// the result arrives while the keys are still reserved.
	PaymentHold = 10 * time.Minute
	// A payment isn't started this close to expiry: the order could expire
	// between the charge and recording it, taking money for nothing.
	payMargin = 30 * time.Second
	// Unpaid orders one account may hold at once. Each reserves stock other
	// buyers can't get, so without a cap one account could hoard it all.
	MaxPendingOrders = 3
	maxItems         = 20
	maxQuantity      = 10
	minIdemKeyLen    = 8
	maxIdemKeyLen    = 128
)

type Service struct {
	pool    *pgxpool.Pool
	q       *db.Queries
	cipher  *keys.Cipher
	gateway payment.Gateway
	log     *slog.Logger
	hold    time.Duration
}

func NewService(pool *pgxpool.Pool, cipher *keys.Cipher, gateway payment.Gateway, log *slog.Logger) *Service {
	return &Service{pool: pool, q: db.New(pool), cipher: cipher, gateway: gateway, log: log, hold: ReservationHold}
}

// ---------------------------------------------------------------------------
// Views
// ---------------------------------------------------------------------------

type LicenseKey struct {
	ID         int64      `json:"id"`
	Code       string     `json:"code"`
	RevealedAt *time.Time `json:"revealed_at"`
}

type ItemProduct struct {
	Slug     string         `json:"slug"`
	Name     string         `json:"name"`
	CoverURL *string        `json:"cover_url"`
	Platform catalog.Lookup `json:"platform"`
	Region   catalog.Lookup `json:"region"`
}

type ItemSeller struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

type OrderItem struct {
	ID             int64        `json:"id"`
	OfferID        int64        `json:"offer_id"`
	Product        ItemProduct  `json:"product"`
	Seller         ItemSeller   `json:"seller"`
	UnitPriceCents int32        `json:"unit_price_cents"`
	Quantity       int32        `json:"quantity"`
	LineTotalCents int32        `json:"line_total_cents"`
	Keys           []LicenseKey `json:"keys,omitempty"` // only for paid orders
}

type Order struct {
	ID            uuid.UUID   `json:"id"`
	Status        string      `json:"status"`
	TotalCents    int32       `json:"total_cents"`
	Currency      string      `json:"currency"`
	PaymentRef    *string     `json:"payment_ref"`
	FailureReason *string     `json:"failure_reason"`
	ExpiresAt     time.Time   `json:"expires_at"`
	PaidAt        *time.Time  `json:"paid_at"`
	CreatedAt     time.Time   `json:"created_at"`
	Items         []OrderItem `json:"items"`
}

type OrderSummary struct {
	ID         uuid.UUID `json:"id"`
	Status     string    `json:"status"`
	TotalCents int32     `json:"total_cents"`
	Currency   string    `json:"currency"`
	ItemCount  int32     `json:"item_count"`
	CreatedAt  time.Time `json:"created_at"`
}

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

var errOrderNotFound = httpx.NotFound("order not found")

type StockShortfall struct {
	OfferID   int64 `json:"offer_id"`
	Requested int32 `json:"requested"`
	Available int32 `json:"available"`
}

func insufficientStock(items []StockShortfall) error {
	e := httpx.NewError(http.StatusConflict, "insufficient_stock", "some items don't have enough keys left")
	e.Details = map[string]any{"items": items}
	return e
}

func notPayable(status string) error {
	return httpx.NewError(http.StatusConflict, "order_not_payable", "this order is "+status+" and can't be paid")
}

var errAboutToExpire = httpx.NewError(http.StatusConflict, "order_not_payable",
	"this order's reservation is about to run out; place the order again")

// errIdempotentReplay is internal: reserve found the key already used.
var errIdempotentReplay = errors.New("idempotency key already used")

var errTooManyPending = httpx.NewError(http.StatusConflict, "too_many_pending_orders",
	fmt.Sprintf("you have %d unpaid orders; pay for or wait out one before placing another", MaxPendingOrders))

// ---------------------------------------------------------------------------
// Expiry
// ---------------------------------------------------------------------------

// ReleaseExpired expires unpaid orders past their deadline and puts their
// keys back on sale. It runs lazily before reservations and order reads, so
// production needs no background job (which would keep Neon awake).
func (s *Service) ReleaseExpired(ctx context.Context) error {
	n, err := s.q.ReleaseExpiredReservations(ctx)
	if err != nil {
		return fmt.Errorf("release expired reservations: %w", err)
	}
	if n > 0 {
		s.log.Info("released expired reservations", "keys", n)
	}
	return nil
}

// RunReaper calls ReleaseExpired every interval until ctx ends. Used in
// development; off in production (REAPER_INTERVAL=0).
func (s *Service) RunReaper(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.ReleaseExpired(ctx); err != nil && ctx.Err() == nil {
				s.log.Error("reaper", "err", err)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Place order
// ---------------------------------------------------------------------------

type ItemRequest struct {
	OfferID  int64 `json:"offer_id"`
	Quantity int32 `json:"quantity"`
}

func validateItems(items []ItemRequest) ([]ItemRequest, error) {
	if len(items) == 0 || len(items) > maxItems {
		return nil, httpx.NewError(http.StatusUnprocessableEntity, "invalid_items", fmt.Sprintf("an order needs 1 to %d items", maxItems))
	}
	// Merge repeated offers; keep the first-seen order.
	idx := map[int64]int{}
	var out []ItemRequest
	for _, it := range items {
		if it.OfferID <= 0 || it.Quantity <= 0 {
			return nil, httpx.NewError(http.StatusUnprocessableEntity, "invalid_items", "each item needs an offer_id and a positive quantity")
		}
		if i, ok := idx[it.OfferID]; ok {
			out[i].Quantity += it.Quantity
		} else {
			idx[it.OfferID] = len(out)
			out = append(out, it)
		}
	}
	for _, it := range out {
		if it.Quantity > maxQuantity {
			return nil, httpx.NewError(http.StatusUnprocessableEntity, "invalid_items", fmt.Sprintf("at most %d of each item", maxQuantity))
		}
	}
	return out, nil
}

// CreateOrder reserves keys for the items and creates a pending order.
// The same idempotency key always returns the same order (created=false), so a
// double click or a retried request never reserves keys twice.
func (s *Service) CreateOrder(ctx context.Context, userID int64, idemKey string, items []ItemRequest) (Order, bool, error) {
	if l := len(idemKey); l < minIdemKeyLen || l > maxIdemKeyLen {
		return Order{}, false, httpx.BadRequest(fmt.Sprintf("Idempotency-Key header must be %d-%d characters", minIdemKeyLen, maxIdemKeyLen))
	}
	if id, err := s.q.GetOrderIDByIdempotencyKey(ctx, db.GetOrderIDByIdempotencyKeyParams{UserID: userID, IdempotencyKey: idemKey}); err == nil {
		o, err := s.GetOrder(ctx, userID, id)
		return o, false, err
	} else if !errors.Is(err, db.ErrNoRows) {
		return Order{}, false, err
	}

	items, err := validateItems(items)
	if err != nil {
		return Order{}, false, err
	}
	if err := s.ReleaseExpired(ctx); err != nil {
		return Order{}, false, err
	}

	orderID, err := s.reserve(ctx, userID, idemKey, items)
	if errors.Is(err, errIdempotentReplay) || db.IsUniqueViolation(err, db.ConstraintOrdersIdempotency) {
		// A concurrent request with the same key won the race: return its order.
		id, err := s.q.GetOrderIDByIdempotencyKey(ctx, db.GetOrderIDByIdempotencyKeyParams{UserID: userID, IdempotencyKey: idemKey})
		if err != nil {
			return Order{}, false, err
		}
		o, err := s.GetOrder(ctx, userID, id)
		return o, false, err
	}
	if err != nil {
		return Order{}, false, err
	}
	o, err := s.GetOrder(ctx, userID, orderID)
	return o, true, err
}

// reserve runs the whole reservation in one transaction: prices come from the
// database (never the client), and keys are locked with SKIP LOCKED so
// concurrent buyers never get the same key. Any shortfall rolls everything back.
func (s *Service) reserve(ctx context.Context, userID int64, idemKey string, items []ItemRequest) (uuid.UUID, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := s.q.WithTx(tx)

	// Holds this user's row until commit: their parallel checkouts queue up
	// here, so each one counts the others' orders.
	if err := q.LockUser(ctx, userID); err != nil {
		return uuid.Nil, err
	}
	// A parallel request with the same key may have committed while we
	// waited for the lock: that's a replay, not a new order to count.
	if _, err := q.GetOrderIDByIdempotencyKey(ctx, db.GetOrderIDByIdempotencyKeyParams{UserID: userID, IdempotencyKey: idemKey}); err == nil {
		return uuid.Nil, errIdempotentReplay
	} else if !errors.Is(err, db.ErrNoRows) {
		return uuid.Nil, err
	}
	pending, err := q.CountPendingOrders(ctx, userID)
	if err != nil {
		return uuid.Nil, err
	}
	if pending >= MaxPendingOrders {
		return uuid.Nil, errTooManyPending
	}

	ids := make([]int64, len(items))
	for i, it := range items {
		ids[i] = it.OfferID
	}
	priced, err := q.PriceOffers(ctx, ids)
	if err != nil {
		return uuid.Nil, err
	}
	prices := make(map[int64]db.PriceOffersRow, len(priced))
	for _, p := range priced {
		prices[p.ID] = p
	}
	var total int64
	currency := ""
	for _, it := range items {
		p, ok := prices[it.OfferID]
		if !ok {
			return uuid.Nil, httpx.NewError(http.StatusUnprocessableEntity, "offer_not_found", fmt.Sprintf("offer %d doesn't exist", it.OfferID))
		}
		if currency == "" {
			currency = p.Currency
		} else if p.Currency != currency {
			return uuid.Nil, httpx.NewError(http.StatusUnprocessableEntity, "mixed_currency", "all items must be in the same currency")
		}
		total += int64(p.PriceCents) * int64(it.Quantity)
	}
	if total > math.MaxInt32 {
		return uuid.Nil, httpx.NewError(http.StatusUnprocessableEntity, "order_too_large", "order total is too large")
	}

	expires := time.Now().Add(s.hold)
	orderID, err := q.CreateOrder(ctx, db.CreateOrderParams{
		UserID: userID, TotalCents: int32(total), Currency: currency, IdempotencyKey: idemKey, ExpiresAt: expires,
	})
	if err != nil {
		return uuid.Nil, err
	}

	var short []StockShortfall
	for _, it := range items {
		itemID, err := q.CreateOrderItem(ctx, db.CreateOrderItemParams{
			OrderID: orderID, OfferID: it.OfferID, UnitPriceCents: prices[it.OfferID].PriceCents, Quantity: it.Quantity,
		})
		if err != nil {
			return uuid.Nil, err
		}
		keyIDs, err := q.LockAvailableKeys(ctx, db.LockAvailableKeysParams{OfferID: it.OfferID, Qty: it.Quantity})
		if err != nil {
			return uuid.Nil, err
		}
		if int32(len(keyIDs)) < it.Quantity {
			// Keep checking the other items, so the 409 lists every problem.
			short = append(short, StockShortfall{OfferID: it.OfferID, Requested: it.Quantity, Available: int32(len(keyIDs))})
			continue
		}
		n, err := q.ReserveKeys(ctx, db.ReserveKeysParams{
			OrderID:       uuid.NullUUID{UUID: orderID, Valid: true},
			OrderItemID:   pgtype.Int8{Int64: itemID, Valid: true},
			ReservedUntil: pgtype.Timestamptz{Time: expires, Valid: true},
			Ids:           keyIDs,
		})
		if err != nil {
			return uuid.Nil, err
		}
		if n != int64(len(keyIDs)) { // can't happen while we hold the row locks
			return uuid.Nil, fmt.Errorf("reserved %d of %d locked keys", n, len(keyIDs))
		}
	}
	if len(short) > 0 {
		return uuid.Nil, insufficientStock(short)
	}
	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, err
	}
	return orderID, nil
}

// ---------------------------------------------------------------------------
// Pay
// ---------------------------------------------------------------------------

type PayRequest struct {
	CardNumber string `json:"card_number"`
	Expiry     string `json:"expiry"`
	CVC        string `json:"cvc"`
}

type PayResponse struct {
	PaymentRef string `json:"payment_ref"`
	Status     string `json:"status"`
}

// Pay starts a payment. The result arrives later by webhook; meanwhile the
// order stays pending with its payment_ref set ("processing").
func (s *Service) Pay(ctx context.Context, userID int64, orderID uuid.UUID, card PayRequest) (PayResponse, error) {
	if err := s.ReleaseExpired(ctx); err != nil {
		return PayResponse{}, err
	}
	o, err := s.q.GetOrderForUser(ctx, db.GetOrderForUserParams{ID: orderID, UserID: userID})
	if errors.Is(err, db.ErrNoRows) {
		return PayResponse{}, errOrderNotFound
	}
	if err != nil {
		return PayResponse{}, err
	}
	if o.Status != "pending" {
		return PayResponse{}, notPayable(o.Status)
	}
	if o.PaymentRef.Valid {
		// Already submitted (double click, retry): report the same payment.
		return PayResponse{PaymentRef: o.PaymentRef.String, Status: "processing"}, nil
	}
	if time.Until(o.ExpiresAt) < payMargin {
		return PayResponse{}, errAboutToExpire
	}

	// Keyed by order: parallel pay requests that all got past the checks
	// above get one payment from the provider, not one charge each.
	p, err := s.gateway.CreatePayment(ctx, payment.Request{
		IdempotencyKey: "order:" + o.ID.String(),
		OrderID:        o.ID, AmountCents: o.TotalCents, Currency: o.Currency,
		CardNumber: card.CardNumber, Expiry: card.Expiry, CVC: card.CVC,
	})
	if errors.Is(err, payment.ErrInvalidCard) {
		return PayResponse{}, httpx.NewError(http.StatusUnprocessableEntity, "invalid_card", err.Error())
	}
	if err != nil {
		return PayResponse{}, httpx.NewError(http.StatusBadGateway, "payment_provider_error", "the payment provider is unavailable, try again")
	}

	n, err := s.q.SetPaymentRef(ctx, db.SetPaymentRefParams{
		ID: o.ID, PaymentRef: pgtype.Text{String: p.Ref, Valid: true}, HoldSecs: int32(PaymentHold / time.Second),
	})
	if err != nil {
		return PayResponse{}, err
	}
	if n == 0 {
		// A parallel request recorded the payment first (the same one, by
		// the idempotency key), or the order changed meanwhile. In the latter
		// case the payment's success webhook won't match the order and is
		// logged for a refund.
		cur, err := s.q.GetOrderForUser(ctx, db.GetOrderForUserParams{ID: orderID, UserID: userID})
		if err != nil {
			return PayResponse{}, err
		}
		if cur.Status == "pending" && cur.PaymentRef.Valid {
			return PayResponse{PaymentRef: cur.PaymentRef.String, Status: "processing"}, nil
		}
		return PayResponse{}, notPayable(cur.Status)
	}
	return PayResponse{PaymentRef: p.Ref, Status: p.Status}, nil
}

// ---------------------------------------------------------------------------
// Webhook
// ---------------------------------------------------------------------------

// HandlePaymentEvent applies a verified provider event. It is safe to call
// any number of times with the same event: the first call records the event
// id and later calls change nothing.
func (s *Service) HandlePaymentEvent(ctx context.Context, ev payment.Event, raw []byte) (string, error) {
	orderID, _ := uuid.Parse(ev.Data.OrderID) // unknown or invalid → uuid.Nil, matches no order

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := s.q.WithTx(tx)

	n, err := q.InsertPaymentEvent(ctx, db.InsertPaymentEventParams{
		ProviderEventID: ev.ID, OrderID: orderID, Type: ev.Type, Payload: raw,
	})
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "duplicate", tx.Commit(ctx)
	}

	result, err := s.applyEvent(ctx, q, ev, orderID)
	if err != nil {
		return "", err
	}
	return result, tx.Commit(ctx)
}

func (s *Service) applyEvent(ctx context.Context, q *db.Queries, ev payment.Event, orderID uuid.UUID) (string, error) {
	log := s.log.With("event", ev.ID, "type", ev.Type, "order", ev.Data.OrderID, "payment_ref", ev.Data.PaymentRef)

	o, err := q.GetOrderForUpdate(ctx, orderID) // row lock: serializes with expiry and other events
	if errors.Is(err, db.ErrNoRows) {
		log.Warn("payment event for unknown order, ignored")
		return "ignored", nil
	}
	if err != nil {
		return "", err
	}
	if !o.PaymentRef.Valid || o.PaymentRef.String != ev.Data.PaymentRef {
		if ev.Type == payment.EventSucceeded {
			// Money was taken for a payment no order recorded.
			log.Error("successful payment doesn't match the order's payment; refund needed")
			return "ignored", nil
		}
		log.Warn("payment event doesn't match the order's payment, ignored")
		return "ignored", nil
	}
	if ev.Data.AmountCents != o.TotalCents || ev.Data.Currency != o.Currency {
		log.Error("payment amount doesn't match the order, ignored",
			"amount", ev.Data.AmountCents, "order_total", o.TotalCents)
		return "ignored", nil
	}

	switch ev.Type {
	case payment.EventSucceeded:
		paid, err := q.MarkOrderPaid(ctx, o.ID)
		if err != nil {
			return "", err
		}
		if paid == 0 {
			if o.Status == "paid" {
				return "ignored", nil
			}
			// Money arrived after the reservation ran out and the keys may be
			// sold to someone else. A real system would refund here.
			log.Warn("payment succeeded for an order that is no longer payable; refund needed", "status", o.Status)
			return "late_payment", nil
		}
		sold, err := q.SellOrderKeys(ctx, uuid.NullUUID{UUID: o.ID, Valid: true})
		if err != nil {
			return "", err
		}
		log.Info("order paid", "keys_sold", sold)
		return "paid", nil

	case payment.EventFailed:
		failed, err := q.MarkOrderFailed(ctx, db.MarkOrderFailedParams{
			ID: o.ID, FailureReason: pgtype.Text{String: ev.Data.FailureReason, Valid: ev.Data.FailureReason != ""},
		})
		if err != nil {
			return "", err
		}
		if failed == 0 {
			return "ignored", nil
		}
		released, err := q.ReleaseOrderKeys(ctx, uuid.NullUUID{UUID: o.ID, Valid: true})
		if err != nil {
			return "", err
		}
		log.Info("payment failed, keys released", "keys", released, "reason", ev.Data.FailureReason)
		return "failed", nil

	default:
		log.Warn("unknown payment event type, ignored")
		return "ignored", nil
	}
}

// ---------------------------------------------------------------------------
// Read
// ---------------------------------------------------------------------------

// GetOrder returns the user's order; someone else's order is "not found", so
// order ids can't be probed. Keys are decrypted only for paid orders, and the
// first view stamps revealed_at.
func (s *Service) GetOrder(ctx context.Context, userID int64, id uuid.UUID) (Order, error) {
	if err := s.ReleaseExpired(ctx); err != nil {
		return Order{}, err
	}
	row, err := s.q.GetOrderForUser(ctx, db.GetOrderForUserParams{ID: id, UserID: userID})
	if errors.Is(err, db.ErrNoRows) {
		return Order{}, errOrderNotFound
	}
	if err != nil {
		return Order{}, err
	}
	o := Order{
		ID: row.ID, Status: row.Status, TotalCents: row.TotalCents, Currency: row.Currency,
		PaymentRef: textPtr(row.PaymentRef), FailureReason: textPtr(row.FailureReason),
		ExpiresAt: row.ExpiresAt, PaidAt: timePtr(row.PaidAt), CreatedAt: row.CreatedAt,
	}

	items, err := s.q.ListOrderItems(ctx, id)
	if err != nil {
		return Order{}, err
	}
	o.Items = make([]OrderItem, 0, len(items))
	byID := map[int64]int{}
	for i, it := range items {
		byID[it.ID] = i
		o.Items = append(o.Items, OrderItem{
			ID: it.ID, OfferID: it.OfferID, UnitPriceCents: it.UnitPriceCents, Quantity: it.Quantity,
			LineTotalCents: it.UnitPriceCents * it.Quantity, // order totals are capped at int32 when placed
			Product: ItemProduct{
				Slug: it.ProductSlug, Name: it.ProductName, CoverURL: textPtr(it.ProductCoverUrl),
				Platform: catalog.Lookup{ID: it.PlatformID, Slug: it.PlatformSlug, Name: it.PlatformName},
				Region:   catalog.Lookup{ID: it.RegionID, Slug: it.RegionSlug, Name: it.RegionName},
			},
			Seller: ItemSeller{ID: it.SellerID, Name: it.SellerName},
		})
	}

	if o.Status == "paid" {
		oid := uuid.NullUUID{UUID: id, Valid: true}
		if err := s.q.MarkKeysRevealed(ctx, oid); err != nil {
			return Order{}, err
		}
		ks, err := s.q.ListSoldKeys(ctx, oid)
		if err != nil {
			return Order{}, err
		}
		for _, k := range ks {
			code, err := s.cipher.Decrypt(k.CodeEncrypted)
			if err != nil {
				return Order{}, fmt.Errorf("key %d: %w", k.ID, err)
			}
			if i, ok := byID[k.OrderItemID.Int64]; ok {
				o.Items[i].Keys = append(o.Items[i].Keys, LicenseKey{ID: k.ID, Code: code, RevealedAt: timePtr(k.RevealedAt)})
			}
		}
	}
	return o, nil
}

func (s *Service) ListOrders(ctx context.Context, userID int64) ([]OrderSummary, error) {
	if err := s.ReleaseExpired(ctx); err != nil {
		return nil, err
	}
	rows, err := s.q.ListOrdersForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]OrderSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, OrderSummary{ID: r.ID, Status: r.Status, TotalCents: r.TotalCents,
			Currency: r.Currency, ItemCount: r.ItemCount, CreatedAt: r.CreatedAt})
	}
	return out, nil
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

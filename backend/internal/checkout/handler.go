package checkout

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"eneba-marketplace/backend/internal/auth"
	"eneba-marketplace/backend/internal/httpx"
	"eneba-marketplace/backend/internal/payment"
)

type Handler struct {
	svc           *Service
	webhookSecret []byte
}

func NewHandler(svc *Service, webhookSecret []byte) *Handler {
	return &Handler{svc: svc, webhookSecret: webhookSecret}
}

func orderIDParam(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, errOrderNotFound
	}
	return id, nil
}

// POST /api/orders  (Idempotency-Key header required)
// 201 with a new order; 200 with the existing one when the key was seen before.
func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []ItemRequest `json:"items"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	o, created, err := h.svc.CreateOrder(r.Context(), auth.MustUserID(r.Context()), r.Header.Get("Idempotency-Key"), body.Items)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, status, o)
}

// GET /api/orders
func (h *Handler) ListOrders(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListOrders(r.Context(), auth.MustUserID(r.Context()))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// GET /api/orders/{id}
func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
	id, err := orderIDParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	o, err := h.svc.GetOrder(r.Context(), auth.MustUserID(r.Context()), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store") // holds decrypted keys
	httpx.WriteJSON(w, http.StatusOK, o)
}

// POST /api/orders/{id}/pay
func (h *Handler) Pay(w http.ResponseWriter, r *http.Request) {
	id, err := orderIDParam(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	var body PayRequest
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	res, err := h.svc.Pay(r.Context(), auth.MustUserID(r.Context()), id, body)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, res)
}

// POST /api/payments/webhook — called by the payment provider, not by users.
// The signature is checked against the raw body before anything is parsed.
func (h *Handler) Webhook(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		httpx.WriteError(w, r, httpx.BadRequest("unreadable body"))
		return
	}
	if err := payment.Verify(h.webhookSecret, r.Header.Get(payment.SignatureHeader), raw, time.Now()); err != nil {
		httpx.WriteError(w, r, httpx.NewError(http.StatusUnauthorized, "bad_signature", "invalid webhook signature"))
		return
	}
	var ev payment.Event
	if err := json.Unmarshal(raw, &ev); err != nil || ev.ID == "" || ev.Type == "" {
		httpx.WriteError(w, r, httpx.BadRequest("malformed event"))
		return
	}
	result, err := h.svc.HandlePaymentEvent(r.Context(), ev, raw)
	if err != nil {
		// A 5xx makes the provider retry later; the event id keeps that safe.
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"result": result})
}

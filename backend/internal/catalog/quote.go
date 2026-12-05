package catalog

import (
	"fmt"
	"net/http"

	"eneba-marketplace/backend/internal/db"
	"eneba-marketplace/backend/internal/httpx"
)

// The cart lives in the browser, but every number shown for it comes from
// here: current unit prices, line totals, the total and whether each line can
// be bought. The frontend only displays the quote. Placing the order prices it
// again in the same way (checkout never trusts client prices).

const (
	maxQuoteLines = 20
	maxLineQty    = 10
)

type QuoteLine struct {
	OfferID  int64 `json:"offer_id"`
	Quantity int32 `json:"quantity"`
	// The unit price the buyer last saw (from the product page); used only to
	// flag "price changed". Optional.
	SeenPriceCents *int32 `json:"seen_price_cents,omitempty"`
}

// Line statuses, from most to least serious.
const (
	LineUnavailable  = "unavailable"   // the offer no longer exists
	LineSoldOut      = "sold_out"      // no keys left
	LineLowStock     = "low_stock"     // fewer keys than requested; see stock
	LinePriceChanged = "price_changed" // buyable, but not at the price seen
	LineOK           = "ok"
)

type QuotedLine struct {
	OfferID        int64  `json:"offer_id"`
	Quantity       int32  `json:"quantity"`
	UnitPriceCents *int32 `json:"unit_price_cents"` // null when unavailable
	SeenPriceCents *int32 `json:"seen_price_cents"`
	LineTotalCents int32  `json:"line_total_cents"`
	Stock          int32  `json:"stock"`
	Status         string `json:"status"`
}

type Quote struct {
	Items      []QuotedLine `json:"items"`
	TotalCents int32        `json:"total_cents"` // lines that can be bought now
	Currency   string       `json:"currency"`
	// False while any line is unavailable, sold out or short of stock.
	CanCheckout bool `json:"can_checkout"`
}

func validateQuoteLines(lines []QuoteLine) error {
	if len(lines) == 0 || len(lines) > maxQuoteLines {
		return httpx.NewError(http.StatusUnprocessableEntity, "invalid_items", fmt.Sprintf("give 1 to %d items", maxQuoteLines))
	}
	seen := map[int64]bool{}
	for _, l := range lines {
		if l.OfferID <= 0 || l.Quantity <= 0 || l.Quantity > maxLineQty {
			return httpx.NewError(http.StatusUnprocessableEntity, "invalid_items",
				fmt.Sprintf("each item needs an offer_id and a quantity from 1 to %d", maxLineQty))
		}
		if seen[l.OfferID] {
			return httpx.NewError(http.StatusUnprocessableEntity, "invalid_items", "each offer may appear once")
		}
		seen[l.OfferID] = true
	}
	return nil
}

// buildQuote prices the lines with the current offer rows. It is pure, so the
// rules are unit-tested without a database.
func buildQuote(lines []QuoteLine, offers []db.ListOfferStockRow) Quote {
	byID := make(map[int64]db.ListOfferStockRow, len(offers))
	for _, o := range offers {
		byID[o.ID] = o
	}
	q := Quote{Items: make([]QuotedLine, 0, len(lines)), Currency: "EUR", CanCheckout: true}
	var total int64
	for _, l := range lines {
		ql := QuotedLine{OfferID: l.OfferID, Quantity: l.Quantity, SeenPriceCents: l.SeenPriceCents}
		o, ok := byID[l.OfferID]
		switch {
		case !ok:
			ql.Status = LineUnavailable
		case o.Stock <= 0:
			ql.Status = LineSoldOut
		case o.Stock < l.Quantity:
			ql.Status = LineLowStock
		case l.SeenPriceCents != nil && *l.SeenPriceCents != o.PriceCents:
			ql.Status = LinePriceChanged
		default:
			ql.Status = LineOK
		}
		if ok {
			price := o.PriceCents
			ql.UnitPriceCents = &price
			ql.Stock = o.Stock
			ql.LineTotalCents = o.PriceCents * l.Quantity // ≤ 10 × int32 price; fits for real prices
			q.Currency = o.Currency
		}
		switch ql.Status {
		case LineOK, LinePriceChanged:
			total += int64(ql.LineTotalCents)
		default:
			q.CanCheckout = false
		}
		q.Items = append(q.Items, ql)
	}
	q.TotalCents = int32(min(total, int64(^uint32(0)>>1)))
	return q
}

// POST /api/cart/quote  {items: [{offer_id, quantity, seen_price_cents?}]}
// Read-only; POST only because the cart is a JSON body.
func (h *Handler) Quote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Items []QuoteLine `json:"items"`
	}
	if err := httpx.DecodeJSON(r, &body); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	if err := validateQuoteLines(body.Items); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ids := make([]int64, len(body.Items))
	for i, l := range body.Items {
		ids[i] = l.OfferID
	}
	rows, err := h.q.ListOfferStock(r.Context(), ids)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, buildQuote(body.Items, rows))
}

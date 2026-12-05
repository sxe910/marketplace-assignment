package catalog

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"eneba-marketplace/backend/internal/db"
)

func p32(v int32) *int32 { return &v }

func TestBuildQuote(t *testing.T) {
	offers := []db.ListOfferStockRow{
		{ID: 1, PriceCents: 1000, Currency: "EUR", Stock: 5},
		{ID: 2, PriceCents: 250, Currency: "EUR", Stock: 1},
		{ID: 3, PriceCents: 999, Currency: "EUR", Stock: 0},
		{ID: 4, PriceCents: 1200, Currency: "EUR", Stock: 9},
	}
	q := buildQuote([]QuoteLine{
		{OfferID: 1, Quantity: 3},                            // ok
		{OfferID: 2, Quantity: 2},                            // only 1 left
		{OfferID: 3, Quantity: 1},                            // sold out
		{OfferID: 4, Quantity: 1, SeenPriceCents: p32(1100)}, // price went up
		{OfferID: 99, Quantity: 1},                           // gone
	}, offers)

	want := []struct {
		status    string
		lineTotal int32
	}{{LineOK, 3000}, {LineLowStock, 500}, {LineSoldOut, 999}, {LinePriceChanged, 1200}, {LineUnavailable, 0}}
	for i, w := range want {
		if got := q.Items[i]; got.Status != w.status || got.LineTotalCents != w.lineTotal {
			t.Errorf("line %d: status %s total %d, want %s %d", i, got.Status, got.LineTotalCents, w.status, w.lineTotal)
		}
	}
	if q.Items[4].UnitPriceCents != nil {
		t.Error("unavailable line has a price")
	}
	// Total counts only lines that can be bought now: 3000 + 1200.
	if q.TotalCents != 4200 || q.CanCheckout {
		t.Errorf("total %d can_checkout %v, want 4200 false", q.TotalCents, q.CanCheckout)
	}

	ok := buildQuote([]QuoteLine{{OfferID: 1, Quantity: 1, SeenPriceCents: p32(1000)}}, offers)
	if !ok.CanCheckout || ok.TotalCents != 1000 || ok.Items[0].Status != LineOK {
		t.Errorf("clean cart: %+v", ok)
	}
}

func TestValidateQuoteLines(t *testing.T) {
	for _, bad := range [][]QuoteLine{
		nil,
		{{OfferID: 1, Quantity: 0}},
		{{OfferID: 1, Quantity: 11}},
		{{OfferID: 0, Quantity: 1}},
		{{OfferID: 1, Quantity: 1}, {OfferID: 1, Quantity: 2}},
	} {
		if validateQuoteLines(bad) == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}

func TestNewOfferDiscount(t *testing.T) {
	o := newOffer(1, Seller{}, 999, pgtype.Int4{Int32: 1999, Valid: true}, "EUR", 3)
	if o.DiscountPercent == nil || *o.DiscountPercent != 50 || o.OriginalPriceCents == nil {
		t.Fatalf("discounted offer: %+v", o)
	}
	// An "original" equal to or below the price is not a discount: no badge,
	// no struck-through price.
	for _, orig := range []pgtype.Int4{{}, {Int32: 999, Valid: true}} {
		if o := newOffer(1, Seller{}, 999, orig, "EUR", 3); o.DiscountPercent != nil || o.OriginalPriceCents != nil {
			t.Errorf("original %v: %+v", orig, o)
		}
	}
}

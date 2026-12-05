package catalog

import (
	"github.com/jackc/pgx/v5/pgtype"
)

// JSON shapes of the catalog endpoints. The frontend mirrors them in
// frontend/src/api/types.ts.

type ProductSummary struct {
	ID                 int64   `json:"id"`
	Slug               string  `json:"slug"`
	Name               string  `json:"name"`
	Type               string  `json:"type"`
	Platform           Lookup  `json:"platform"`
	Region             Lookup  `json:"region"`
	CoverURL           *string `json:"cover_url"`
	LowestPriceCents   *int32  `json:"lowest_price_cents"`
	OriginalPriceCents *int32  `json:"original_price_cents"`
	DiscountPercent    *int32  `json:"discount_percent"`
	Currency           string  `json:"currency"`
	OfferCount         int32   `json:"offer_count"`
	InStock            bool    `json:"in_stock"`
}

// setPrice fills the price fields from the cheapest in-stock offer.
// original_price_cents is only reported when it is really a discount.
func (p *ProductSummary) setPrice(price, original pgtype.Int4) {
	p.LowestPriceCents, p.OriginalPriceCents, p.DiscountPercent = nil, nil, nil
	p.InStock = price.Valid
	if !price.Valid {
		return
	}
	v := price.Int32
	p.LowestPriceCents = &v
	if original.Valid && original.Int32 > v {
		o := original.Int32
		d := discountPercent(v, o)
		p.OriginalPriceCents, p.DiscountPercent = &o, &d
	}
}

func discountPercent(price, original int32) int32 {
	// Rounded like the SQL sort key (round(100.0 * …)), so order and labels agree.
	return int32((200*int64(original-price) + int64(original)) / (2 * int64(original)))
}

type FacetValue struct {
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type Facets struct {
	Platform []FacetValue `json:"platform"`
	Region   []FacetValue `json:"region"`
	Type     []FacetValue `json:"type"`
	Genre    []FacetValue `json:"genre"`
}

type PriceRange struct {
	MinCents int32 `json:"min_cents"`
	MaxCents int32 `json:"max_cents"`
}

type PageMeta struct {
	Page       int `json:"page"`
	PerPage    int `json:"per_page"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

type ProductList struct {
	Items      []ProductSummary `json:"items"`
	Facets     Facets           `json:"facets"`
	PriceRange *PriceRange      `json:"price_range"`
	Meta       PageMeta         `json:"meta"`
	DidYouMean *string          `json:"did_you_mean"`
}

type Seller struct {
	ID         int32   `json:"id"`
	Name       string  `json:"name"`
	Rating     float64 `json:"rating"`
	SalesCount int32   `json:"sales_count"`
}

type Offer struct {
	ID                 int64  `json:"id"`
	Seller             Seller `json:"seller"`
	PriceCents         int32  `json:"price_cents"`
	OriginalPriceCents *int32 `json:"original_price_cents"` // only when it is a real discount
	DiscountPercent    *int32 `json:"discount_percent"`
	Currency           string `json:"currency"`
	Stock              int32  `json:"stock"`
	IsBestPrice        bool   `json:"is_best_price"`
}

// newOffer fills the price fields the same way setPrice does for summaries:
// one discount formula for every response, computed only on the server.
func newOffer(id int64, seller Seller, price int32, original pgtype.Int4, currency string, stock int32) Offer {
	o := Offer{ID: id, Seller: seller, PriceCents: price, Currency: currency, Stock: stock}
	if original.Valid && original.Int32 > price {
		orig := original.Int32
		d := discountPercent(price, orig)
		o.OriginalPriceCents, o.DiscountPercent = &orig, &d
	}
	return o
}

type ProductDetail struct {
	ProductSummary
	Description string   `json:"description"`
	ReleaseDate *string  `json:"release_date"`
	Genres      []Lookup `json:"genres"`
	Offers      []Offer  `json:"offers"`
}

type Suggestion struct {
	Slug             string   `json:"slug"`
	Name             string   `json:"name"`
	Platform         Lookup   `json:"platform"`
	Region           Lookup   `json:"region"`
	CoverURL         *string  `json:"cover_url"`
	LowestPriceCents *int32   `json:"lowest_price_cents"`
	Currency         string   `json:"currency"`
	Highlight        [][2]int `json:"highlight"`
}

// ProductTypes matches the CHECK constraint on products.type.
var ProductTypes = []struct{ Slug, Name string }{
	{"game", "Game"},
	{"dlc", "DLC"},
	{"gift_card", "Gift card"},
	{"subscription", "Subscription"},
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

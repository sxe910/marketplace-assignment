package catalog

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"eneba-marketplace/backend/internal/db"
	"eneba-marketplace/backend/internal/httpx"
	"eneba-marketplace/backend/internal/search"
)

const (
	DefaultPerPage = 24
	MaxPerPage     = 48 // keeps responses (and Neon egress) small
	maxPage        = 500
	maxListValues  = 20
	maxQueryLen    = 100
	suggestLimit   = 8
)

// ParseProductQuery reads the store's query string. Facets are comma
// separated slugs; prices are whole currency units (decimals allowed).
func ParseProductQuery(v url.Values) (ProductQuery, error) {
	pq := ProductQuery{Page: 1, PerPage: DefaultPerPage}

	raw := strings.TrimSpace(v.Get("q"))
	if len([]rune(raw)) > maxQueryLen {
		return pq, httpx.BadRequest("q is too long")
	}
	pq.Q = search.Normalize(raw)

	var err error
	if pq.Platforms, err = slugList(v, "platform"); err != nil {
		return pq, err
	}
	if pq.Regions, err = slugList(v, "region"); err != nil {
		return pq, err
	}
	if pq.Types, err = slugList(v, "type"); err != nil {
		return pq, err
	}
	if pq.Genres, err = slugList(v, "genre"); err != nil {
		return pq, err
	}
	if pq.PriceMin, err = priceParam(v, "price_min"); err != nil {
		return pq, err
	}
	if pq.PriceMax, err = priceParam(v, "price_max"); err != nil {
		return pq, err
	}
	if s := v.Get("in_stock"); s != "" {
		if pq.InStock, err = strconv.ParseBool(s); err != nil {
			return pq, httpx.BadRequest("in_stock must be true or false")
		}
	}

	pq.Sort = v.Get("sort")
	switch {
	case pq.Sort == "":
		pq.Sort = SortPopular
		if pq.Q != "" {
			pq.Sort = SortRelevance
		}
	case !publicSorts[pq.Sort]:
		return pq, httpx.BadRequest("unknown sort " + strconv.Quote(pq.Sort))
	}

	if pq.Page, err = intParam(v, "page", 1, 1, maxPage); err != nil {
		return pq, err
	}
	if pq.PerPage, err = intParam(v, "per_page", DefaultPerPage, 1, MaxPerPage); err != nil {
		return pq, err
	}
	return pq, nil
}

func slugList(v url.Values, name string) ([]string, error) {
	s := v.Get(name)
	if s == "" {
		return nil, nil
	}
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" || seen[part] {
			continue
		}
		if len(part) > 64 {
			return nil, httpx.BadRequest(name + " value is too long")
		}
		seen[part] = true
		out = append(out, part)
	}
	if len(out) > maxListValues {
		return nil, httpx.BadRequest(fmt.Sprintf("at most %d %s values", maxListValues, name))
	}
	return out, nil
}

func priceParam(v url.Values, name string) (*int32, error) {
	s := v.Get(name)
	if s == "" {
		return nil, nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 || f > 1e6 || math.IsNaN(f) {
		return nil, httpx.BadRequest(name + " must be a price between 0 and 1000000")
	}
	cents := int32(math.Round(f * 100))
	return &cents, nil
}

func intParam(v url.Values, name string, def, lo, hi int) (int, error) {
	s := v.Get(name)
	if s == "" {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, httpx.BadRequest(fmt.Sprintf("%s must be a whole number from %d to %d", name, lo, hi))
	}
	return n, nil
}

// statsKey identifies the filters (not sort or page) for the stats cache.
func statsKey(pq ProductQuery) string {
	p := func(c *int32) string {
		if c == nil {
			return ""
		}
		return strconv.Itoa(int(*c))
	}
	return strings.Join([]string{pq.Q,
		strings.Join(pq.Platforms, ","), strings.Join(pq.Regions, ","),
		strings.Join(pq.Types, ","), strings.Join(pq.Genres, ","),
		p(pq.PriceMin), p(pq.PriceMax), strconv.FormatBool(pq.InStock)}, "|")
}

// GET /api/products
func (h *Handler) ListProducts(w http.ResponseWriter, r *http.Request) {
	pq, err := ParseProductQuery(r.URL.Query())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	ctx := r.Context()

	stats, err := h.stats.GetOrLoad(ctx, statsKey(pq), func(ctx context.Context) (Stats, error) {
		return h.store.Stats(ctx, pq)
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	items := []ProductSummary{}
	if (pq.Page-1)*pq.PerPage < stats.Total {
		if items, err = h.store.List(ctx, pq); err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}

	res := ProductList{
		Items:      items,
		Facets:     stats.Facets,
		PriceRange: stats.PriceRange,
		Meta: PageMeta{
			Page: pq.Page, PerPage: pq.PerPage, Total: stats.Total,
			TotalPages: (stats.Total + pq.PerPage - 1) / pq.PerPage,
		},
	}
	// "Did you mean" only when the words themselves matched nothing; if
	// filters emptied the page, the user needs fewer filters, not a new query.
	if pq.Q != "" && stats.QMatches == 0 {
		if s, err := h.store.DidYouMean(ctx, pq.Q); err != nil {
			httpx.WriteError(w, r, err)
			return
		} else if s != "" {
			res.DidYouMean = &s
		}
	}

	w.Header().Set("Cache-Control", "public, max-age=30")
	httpx.WriteJSON(w, http.StatusOK, res)
}

// GET /api/search/suggest?q= — top matches for the header autocomplete.
func (h *Handler) Suggest(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(raw)) > maxQueryLen {
		httpx.WriteError(w, r, httpx.BadRequest("q is too long"))
		return
	}
	q := search.Normalize(raw)
	items := []Suggestion{}
	if len([]rune(q)) >= search.MinQueryLen {
		var err error
		items, err = h.suggest.GetOrLoad(r.Context(), q, func(ctx context.Context) ([]Suggestion, error) {
			ps, err := h.store.List(ctx, ProductQuery{Q: q, Sort: SortRelevance, Page: 1, PerPage: suggestLimit})
			if err != nil {
				return nil, err
			}
			out := make([]Suggestion, 0, len(ps))
			for _, p := range ps {
				hl := search.Highlight(p.Name, q)
				if hl == nil {
					hl = [][2]int{} // the frontend expects an array, never null
				}
				out = append(out, Suggestion{
					Slug: p.Slug, Name: p.Name, Platform: p.Platform, Region: p.Region,
					CoverURL: p.CoverURL, LowestPriceCents: p.LowestPriceCents, Currency: p.Currency,
					Highlight: hl,
				})
			}
			return out, nil
		})
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

var errProductNotFound = httpx.NotFound("product not found")

// GET /api/products/{slug}
func (h *Handler) GetProduct(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	row, err := h.q.GetProductBySlug(ctx, chi.URLParam(r, "slug"))
	if errors.Is(err, db.ErrNoRows) {
		httpx.WriteError(w, r, errProductNotFound)
		return
	}
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	genres, err := h.q.ListProductGenres(ctx, row.ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	offers, err := h.q.ListOffersForProduct(ctx, row.ID)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	d := ProductDetail{
		ProductSummary: ProductSummary{
			ID: row.ID, Slug: row.Slug, Name: row.Name, Type: row.Type,
			Platform:   Lookup{row.PlatformID, row.PlatformSlug, row.PlatformName},
			Region:     Lookup{row.RegionID, row.RegionSlug, row.RegionName},
			CoverURL:   textPtr(row.CoverUrl),
			Currency:   "EUR",
			OfferCount: int32(len(offers)),
		},
		Description: row.Description,
		Genres:      make([]Lookup, 0, len(genres)),
		Offers:      make([]Offer, 0, len(offers)),
	}
	if row.ReleaseDate.Valid {
		s := row.ReleaseDate.Time.Format("2006-01-02")
		d.ReleaseDate = &s
	}
	for _, g := range genres {
		d.Genres = append(d.Genres, Lookup{g.ID, g.Slug, g.Name})
	}

	// Offers come sorted by price; the first one in stock is the best price.
	best := -1
	for i, o := range offers {
		d.Offers = append(d.Offers, newOffer(o.ID,
			Seller{o.SellerID, o.SellerName, o.SellerRating, o.SellerSalesCount},
			o.PriceCents, o.OriginalPriceCents, o.Currency, o.Stock))
		if best < 0 && o.Stock > 0 {
			best = i
		}
	}
	if best >= 0 {
		b := &d.Offers[best]
		b.IsBestPrice = true
		price := b.PriceCents
		d.Currency = b.Currency
		d.LowestPriceCents = &price
		d.InStock = true
		d.OriginalPriceCents, d.DiscountPercent = b.OriginalPriceCents, b.DiscountPercent
	}

	// Short: stock changes as people buy.
	w.Header().Set("Cache-Control", "public, max-age=15")
	httpx.WriteJSON(w, http.StatusOK, d)
}

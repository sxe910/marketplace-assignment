package catalog

import (
	"context"
	"net/url"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"eneba-marketplace/backend/internal/dbtest"
	"eneba-marketplace/backend/internal/search"
)

// catalogFixture inserts a tiny catalog inside a transaction that is rolled
// back after the test. Slugs carry a random suffix, so assertions only look at
// this test's rows.
type catalogFixture struct {
	tx              pgx.Tx
	store           *Store
	pfA, pfB, genre string
}

func newCatalogFixture(t *testing.T) *catalogFixture {
	t.Helper()
	ctx := context.Background()
	tx := dbtest.Tx(t)
	sfx := uuid.NewString()[:8]
	f := &catalogFixture{tx: tx, store: NewStore(tx), pfA: "pfa-" + sfx, pfB: "pfb-" + sfx, genre: "gen-" + sfx}

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO platforms (slug, name) VALUES ($1, 'Platform A'), ($2, 'Platform B')`, f.pfA, f.pfB)
	exec(`INSERT INTO regions (slug, name) VALUES ($1, 'Region')`, "rg-"+sfx)
	exec(`INSERT INTO genres (slug, name) VALUES ($1, 'Genre')`, f.genre)
	exec(`INSERT INTO sellers (name, rating) VALUES ($1, 4.2)`, "seller-"+sfx)

	type product struct {
		name, platform string
		price          int
		original       *int
		keys           int
		genre          bool
	}
	orig := 4000
	products := []product{
		{"The Witcher 3: Wild Hunt " + sfx, f.pfA, 2000, &orig, 3, true},
		{"Cyberpunk 2077 " + sfx, f.pfB, 3000, nil, 2, true},
		{"Elden Ring " + sfx, f.pfA, 5000, nil, 1, false},
		{"Sold Out Saga " + sfx, f.pfA, 1000, nil, 0, false},
	}
	for i, p := range products {
		var productID, offerID int64
		err := tx.QueryRow(ctx, `
			INSERT INTO products (slug, name, name_normalized, type, platform_id, region_id, popularity)
			VALUES ($1, $2, $3, 'game', (SELECT id FROM platforms WHERE slug = $4), (SELECT id FROM regions WHERE slug = $5), $6)
			RETURNING id`, uuid.NewString(), p.name, search.Normalize(p.name), p.platform, "rg-"+sfx, 100*i).Scan(&productID)
		if err != nil {
			t.Fatal(err)
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO offers (product_id, seller_id, price_cents, original_price_cents)
			VALUES ($1, (SELECT id FROM sellers WHERE name = $2), $3, $4) RETURNING id`,
			productID, "seller-"+sfx, p.price, p.original).Scan(&offerID)
		if err != nil {
			t.Fatal(err)
		}
		for range p.keys {
			exec(`INSERT INTO license_keys (offer_id, code_encrypted) VALUES ($1, '\x00')`, offerID)
		}
		if p.genre {
			exec(`INSERT INTO product_genres (product_id, genre_id) VALUES ($1, (SELECT id FROM genres WHERE slug = $2))`, productID, f.genre)
		}
	}
	return f
}

// mine restricts a query to this fixture's platforms.
func (f *catalogFixture) mine(pq ProductQuery) ProductQuery {
	if len(pq.Platforms) == 0 {
		pq.Platforms = []string{f.pfA, f.pfB}
	}
	if pq.Page == 0 {
		pq.Page, pq.PerPage = 1, 24
	}
	return pq
}

func (f *catalogFixture) names(t *testing.T, pq ProductQuery) []string {
	t.Helper()
	items, err := f.store.List(context.Background(), f.mine(pq))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range items {
		out = append(out, search.BaseTitle(p.Name))
	}
	return out
}

func TestSearchToleratesTyposAndPartialNames(t *testing.T) {
	f := newCatalogFixture(t)
	cases := map[string]string{
		"witcer":    "The Witcher 3: Wild Hunt",
		"cyberpnk":  "Cyberpunk 2077",
		"elden":     "Elden Ring",
		"wild hunt": "The Witcher 3: Wild Hunt",
	}
	for q, want := range cases {
		got := f.names(t, ProductQuery{Q: search.Normalize(q), Sort: SortRelevance})
		if len(got) == 0 || !startsWith(got[0], want) {
			t.Errorf("search %q: top result %v, want %q", q, got, want)
		}
	}
	if got := f.names(t, ProductQuery{Q: "zzqxv", Sort: SortRelevance}); len(got) != 0 {
		t.Errorf("nonsense query matched %v", got)
	}
}

func startsWith(s, prefix string) bool { return len(s) >= len(prefix) && s[:len(prefix)] == prefix }

func TestFacetsCountWithOtherFiltersApplied(t *testing.T) {
	f := newCatalogFixture(t)
	st, err := f.store.Stats(context.Background(), f.mine(ProductQuery{Platforms: []string{f.pfA}, InStock: true}))
	if err != nil {
		t.Fatal(err)
	}
	// Platform A, in stock: Witcher and Elden Ring (Sold Out Saga is out).
	if st.Total != 2 {
		t.Fatalf("total = %d, want 2", st.Total)
	}
	count := func(vals []FacetValue, slug string) int {
		i := slices.IndexFunc(vals, func(v FacetValue) bool { return v.Slug == slug })
		if i < 0 {
			t.Fatalf("facet value %s missing", slug)
		}
		return vals[i].Count
	}
	// The platform facet ignores the platform filter itself, so B still shows
	// its in-stock product: ticking A doesn't hide the alternatives.
	if a, b := count(st.Facets.Platform, f.pfA), count(st.Facets.Platform, f.pfB); a != 2 || b != 1 {
		t.Errorf("platform facet A=%d B=%d, want 2 and 1", a, b)
	}
	// Other facets do apply the platform filter: only Witcher (A) has the genre.
	if g := count(st.Facets.Genre, f.genre); g != 1 {
		t.Errorf("genre facet = %d, want 1", g)
	}
	// Price range ignores the price filter but respects the rest.
	if st.PriceRange == nil || st.PriceRange.MinCents != 2000 || st.PriceRange.MaxCents != 5000 {
		t.Errorf("price range = %+v, want 2000-5000", st.PriceRange)
	}
}

func TestPriceFilterAndSorts(t *testing.T) {
	f := newCatalogFixture(t)
	minP, maxP := int32(2500), int32(5000)
	got := f.names(t, ProductQuery{PriceMin: &minP, PriceMax: &maxP, Sort: SortPriceAsc})
	if len(got) != 2 || !startsWith(got[0], "Cyberpunk") || !startsWith(got[1], "Elden") {
		t.Errorf("price 25-50 ascending = %v", got)
	}

	items, err := f.store.List(context.Background(), f.mine(ProductQuery{Sort: SortDiscount, InStock: true}))
	if err != nil {
		t.Fatal(err)
	}
	if !startsWith(items[0].Name, "The Witcher") || items[0].DiscountPercent == nil || *items[0].DiscountPercent != 50 {
		t.Errorf("discount sort: first %q with %v%%", items[0].Name, items[0].DiscountPercent)
	}
	// Out-of-stock products are listed (unless in_stock) but have no price.
	all, _ := f.store.List(context.Background(), f.mine(ProductQuery{Sort: SortPriceAsc}))
	last := all[len(all)-1]
	if !startsWith(last.Name, "Sold Out") || last.InStock || last.LowestPriceCents != nil {
		t.Errorf("out-of-stock product should sort last with no price, got %+v", last)
	}
}

func TestDidYouMean(t *testing.T) {
	f := newCatalogFixture(t)
	got, err := f.store.DidYouMean(context.Background(), search.Normalize("cyberpank 2077"))
	if err != nil {
		t.Fatal(err)
	}
	if !startsWith(got, "Cyberpunk 2077") {
		t.Errorf("did you mean = %q", got)
	}
}

func TestParseProductQuery(t *testing.T) {
	pq, err := ParseProductQuery(url.Values{
		"q": {"  Witcher 3!  "}, "platform": {"steam,gog,steam"}, "price_min": {"9.99"},
		"in_stock": {"true"}, "page": {"2"}, "per_page": {"48"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if pq.Q != "witcher 3" || !slices.Equal(pq.Platforms, []string{"steam", "gog"}) || *pq.PriceMin != 999 ||
		!pq.InStock || pq.Sort != SortRelevance || pq.Page != 2 || pq.PerPage != 48 {
		t.Fatalf("parsed %+v", pq)
	}
	if pq, _ := ParseProductQuery(url.Values{}); pq.Sort != SortPopular || pq.PerPage != DefaultPerPage {
		t.Fatalf("defaults %+v", pq)
	}
	for _, bad := range []url.Values{
		{"sort": {"best_selling"}}, // internal sort, not public
		{"per_page": {"49"}},
		{"page": {"0"}},
		{"price_min": {"-1"}},
		{"in_stock": {"maybe"}},
	} {
		if _, err := ParseProductQuery(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestDiscountPercentRoundsLikeSQL(t *testing.T) {
	for _, c := range []struct{ price, orig, want int32 }{{2000, 4000, 50}, {999, 1999, 50}, {1000, 1500, 33}, {1, 3, 67}} {
		if got := discountPercent(c.price, c.orig); got != c.want {
			t.Errorf("discountPercent(%d, %d) = %d, want %d", c.price, c.orig, got, c.want)
		}
	}
}

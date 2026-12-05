package catalog

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"eneba-marketplace/backend/internal/search"
)

// ProductQuery is a store listing request. Facet fields hold slugs; an empty
// slice means "no filter". Q must already be normalized (search.Normalize).
type ProductQuery struct {
	Q         string
	Platforms []string
	Regions   []string
	Types     []string
	Genres    []string
	PriceMin  *int32 // cents
	PriceMax  *int32 // cents
	InStock   bool
	Sort      string
	Page      int
	PerPage   int

	// Internal filters for homepage blocks; not exposed as query params.
	OnlyDiscounted bool
	ReleasedOnly   bool
}

const (
	SortRelevance   = "relevance"
	SortPriceAsc    = "price_asc"
	SortPriceDesc   = "price_desc"
	SortNewest      = "newest"
	SortPopular     = "popular"
	SortDiscount    = "discount"
	SortBestSelling = "best_selling" // homepage only: paid sales in the last 30 days
)

var publicSorts = map[string]bool{
	SortRelevance: true, SortPriceAsc: true, SortPriceDesc: true,
	SortNewest: true, SortPopular: true, SortDiscount: true,
}

// args collects positional parameters while SQL is assembled, so values are
// never spliced into the query text.
type args struct{ vals []any }

func (a *args) add(v any) string {
	a.vals = append(a.vals, v)
	return fmt.Sprintf("$%d", len(a.vals))
}

// effectiveStockSQL: available keys, plus reservations that already ran out
// (released lazily; see queries/catalog.sql).
const effectiveStockSQL = `(k.status = 'available' OR (k.status = 'reserved' AND k.reserved_until < now()))`

// fromSQL joins each product to its cheapest in-stock offer ("bo", best
// offer). Products with nothing in stock get NULLs there.
const fromSQL = `
FROM products p
JOIN platforms pl ON pl.id = p.platform_id
JOIN regions r ON r.id = p.region_id
LEFT JOIN LATERAL (
	SELECT o.price_cents, o.original_price_cents, o.currency
	FROM offers o
	WHERE o.product_id = p.id
	  AND EXISTS (SELECT 1 FROM license_keys k WHERE k.offer_id = o.id AND ` + effectiveStockSQL + `)
	ORDER BY o.price_cents, o.id
	LIMIT 1
) bo ON true`

const discountSQL = `CASE WHEN bo.original_price_cents > bo.price_cents
	THEN round(100.0 * (bo.original_price_cents - bo.price_cents) / bo.original_price_cents)::int END`

// filterSQL holds one SQL condition per filter group. Facet counts need them
// separately: each facet is counted with every *other* group applied.
type filterSQL struct {
	q, platform, region, typ, genre, price, misc string
}

func (f filterSQL) all() string {
	return strings.Join([]string{f.q, f.platform, f.region, f.typ, f.genre, f.price, f.misc}, " AND ")
}

func and(conds []string) string {
	if len(conds) == 0 {
		return "true"
	}
	return "(" + strings.Join(conds, " AND ") + ")"
}

func buildFilters(pq ProductQuery, a *args) filterSQL {
	f := filterSQL{q: "true", platform: "true", region: "true", typ: "true", genre: "true"}
	if pq.Q != "" {
		f.q = search.MatchSQL(a.add(pq.Q))
	}
	if len(pq.Platforms) > 0 {
		f.platform = "pl.slug = ANY(" + a.add(pq.Platforms) + "::text[])"
	}
	if len(pq.Regions) > 0 {
		f.region = "r.slug = ANY(" + a.add(pq.Regions) + "::text[])"
	}
	if len(pq.Types) > 0 {
		f.typ = "p.type = ANY(" + a.add(pq.Types) + "::text[])"
	}
	if len(pq.Genres) > 0 {
		f.genre = `EXISTS (SELECT 1 FROM product_genres pg JOIN genres g ON g.id = pg.genre_id
			WHERE pg.product_id = p.id AND g.slug = ANY(` + a.add(pq.Genres) + `::text[]))`
	}
	var price []string
	if pq.PriceMin != nil {
		price = append(price, "bo.price_cents >= "+a.add(*pq.PriceMin))
	}
	if pq.PriceMax != nil {
		price = append(price, "bo.price_cents <= "+a.add(*pq.PriceMax))
	}
	f.price = and(price)
	var misc []string
	if pq.InStock {
		misc = append(misc, "bo.price_cents IS NOT NULL")
	}
	if pq.OnlyDiscounted {
		misc = append(misc, "bo.original_price_cents > bo.price_cents")
	}
	if pq.ReleasedOnly {
		misc = append(misc, "p.release_date <= current_date")
	}
	f.misc = and(misc)
	return f
}

func orderSQL(pq ProductQuery, a *args) string {
	switch pq.Sort {
	case SortRelevance:
		if pq.Q != "" {
			return search.ScoreSQL(a.add(pq.Q)) + " DESC, p.id"
		}
		return "p.popularity DESC, p.id"
	case SortPriceAsc:
		return "bo.price_cents ASC NULLS LAST, p.id"
	case SortPriceDesc:
		return "bo.price_cents DESC NULLS LAST, p.id"
	case SortNewest:
		return "p.release_date DESC NULLS LAST, p.id"
	case SortDiscount:
		return "(" + discountSQL + ") DESC NULLS LAST, bo.price_cents, p.id"
	case SortBestSelling:
		return `(SELECT COALESCE(sum(oi.quantity), 0) FROM order_items oi
			JOIN offers o ON o.id = oi.offer_id
			JOIN orders od ON od.id = oi.order_id
			WHERE o.product_id = p.id AND od.status = 'paid' AND od.paid_at > now() - interval '30 days') DESC,
			p.popularity DESC, p.id`
	default: // popular
		return "p.popularity DESC, p.id"
	}
}

// Querier is satisfied by *pgxpool.Pool and pgx.Tx (tests use a
// rolled-back transaction).
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Store reads product listings. Dynamic filters and sorts don't fit sqlc,
// so this SQL is assembled here, always with positional parameters.
type Store struct{ pool Querier }

func NewStore(pool Querier) *Store { return &Store{pool: pool} }

// List returns one page of product summaries.
func (s *Store) List(ctx context.Context, pq ProductQuery) ([]ProductSummary, error) {
	var a args
	where := buildFilters(pq, &a).all()
	order := orderSQL(pq, &a)
	limit := a.add(pq.PerPage)
	offset := a.add((pq.Page - 1) * pq.PerPage)

	sql := `SELECT p.id, p.slug, p.name, p.type, p.cover_url,
		pl.id, pl.slug, pl.name, r.id, r.slug, r.name,
		bo.price_cents, bo.original_price_cents, COALESCE(bo.currency, 'EUR'),
		(SELECT count(*) FROM offers o2 WHERE o2.product_id = p.id)::int` +
		fromSQL + ` WHERE ` + where + ` ORDER BY ` + order + ` LIMIT ` + limit + ` OFFSET ` + offset

	rows, err := s.pool.Query(ctx, sql, a.vals...)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ProductSummary, error) {
		var p ProductSummary
		var cover pgtype.Text
		var price, original pgtype.Int4
		err := row.Scan(&p.ID, &p.Slug, &p.Name, &p.Type, &cover,
			&p.Platform.ID, &p.Platform.Slug, &p.Platform.Name,
			&p.Region.ID, &p.Region.Slug, &p.Region.Name,
			&price, &original, &p.Currency, &p.OfferCount)
		p.CoverURL = textPtr(cover)
		p.setPrice(price, original)
		return p, err
	})
}

// Stats are the parts of a listing that don't depend on sort or page.
type Stats struct {
	Total      int
	QMatches   int // products matching the search text alone, ignoring filters
	Facets     Facets
	PriceRange *PriceRange
}

// Stats counts results, facets and the price range in one round trip.
//
// The CTE "base" holds every product matching the search text, with one
// boolean per filter group. Each facet then counts its values with all
// *other* groups applied, which is the usual faceted-search behavior: ticking
// "Steam" doesn't zero out the other platforms. The price range ignores the
// price filter, so the slider shows what is available.
func (s *Store) Stats(ctx context.Context, pq ProductQuery) (Stats, error) {
	var a args
	f := buildFilters(pq, &a)
	sql := `WITH base AS (
		SELECT p.id, p.platform_id, p.region_id, p.type, bo.price_cents,
			` + f.platform + ` AS f_platform,
			` + f.region + ` AS f_region,
			` + f.typ + ` AS f_type,
			` + f.genre + ` AS f_genre,
			` + f.price + ` AS f_price,
			` + f.misc + ` AS f_misc
		` + fromSQL + `
		WHERE ` + f.q + `
	)
	SELECT 'platform', pl.slug, pl.name, count(b.id), NULL::int, NULL::int
	FROM platforms pl
	LEFT JOIN base b ON b.platform_id = pl.id AND b.f_region AND b.f_type AND b.f_genre AND b.f_price AND b.f_misc
	GROUP BY pl.slug, pl.name
	UNION ALL
	SELECT 'region', rg.slug, rg.name, count(b.id), NULL, NULL
	FROM regions rg
	LEFT JOIN base b ON b.region_id = rg.id AND b.f_platform AND b.f_type AND b.f_genre AND b.f_price AND b.f_misc
	GROUP BY rg.slug, rg.name
	UNION ALL
	SELECT 'type', b.type, b.type, count(*), NULL, NULL
	FROM base b
	WHERE b.f_platform AND b.f_region AND b.f_genre AND b.f_price AND b.f_misc
	GROUP BY b.type
	UNION ALL
	SELECT 'genre', g.slug, g.name, count(b.id), NULL, NULL
	FROM genres g
	LEFT JOIN product_genres pg ON pg.genre_id = g.id
	LEFT JOIN base b ON b.id = pg.product_id AND b.f_platform AND b.f_region AND b.f_type AND b.f_price AND b.f_misc
	GROUP BY g.slug, g.name
	UNION ALL
	SELECT 'total', '', '',
		count(*) FILTER (WHERE f_platform AND f_region AND f_type AND f_genre AND f_price AND f_misc),
		min(price_cents) FILTER (WHERE f_platform AND f_region AND f_type AND f_genre AND f_misc),
		max(price_cents) FILTER (WHERE f_platform AND f_region AND f_type AND f_genre AND f_misc)
	FROM base
	UNION ALL
	SELECT 'qmatches', '', '', count(*), NULL, NULL FROM base
	ORDER BY 1, 3`

	rows, err := s.pool.Query(ctx, sql, a.vals...)
	if err != nil {
		return Stats{}, fmt.Errorf("product stats: %w", err)
	}
	defer rows.Close()

	st := Stats{Facets: Facets{Platform: []FacetValue{}, Region: []FacetValue{}, Type: []FacetValue{}, Genre: []FacetValue{}}}
	typeCounts := map[string]int{}
	for rows.Next() {
		var facet, slug, name string
		var count int
		var lo, hi pgtype.Int4
		if err := rows.Scan(&facet, &slug, &name, &count, &lo, &hi); err != nil {
			return Stats{}, err
		}
		v := FacetValue{Slug: slug, Name: name, Count: count}
		switch facet {
		case "platform":
			st.Facets.Platform = append(st.Facets.Platform, v)
		case "region":
			st.Facets.Region = append(st.Facets.Region, v)
		case "genre":
			st.Facets.Genre = append(st.Facets.Genre, v)
		case "type":
			typeCounts[slug] = count
		case "total":
			st.Total = count
			if lo.Valid && hi.Valid {
				st.PriceRange = &PriceRange{MinCents: lo.Int32, MaxCents: hi.Int32}
			}
		case "qmatches":
			st.QMatches = count
		}
	}
	// Types are a fixed set (a CHECK constraint, not a table): list all of
	// them, in a stable order, with 0 for those that matched nothing.
	for _, t := range ProductTypes {
		st.Facets.Type = append(st.Facets.Type, FacetValue{Slug: t.Slug, Name: t.Name, Count: typeCounts[t.Slug]})
	}
	return st, rows.Err()
}

// DidYouMean returns the closest product title for a search that matched
// nothing at all, or "" if nothing is close enough.
func (s *Store) DidYouMean(ctx context.Context, q string) (string, error) {
	var name string
	err := s.pool.QueryRow(ctx, `
		SELECT p.name FROM products p
		WHERE word_similarity($1, p.name_normalized) >= 0.2
		ORDER BY word_similarity($1, p.name_normalized) DESC, p.popularity DESC
		LIMIT 1`, q).Scan(&name)
	if err == pgx.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("did you mean: %w", err)
	}
	return search.BaseTitle(name), nil
}

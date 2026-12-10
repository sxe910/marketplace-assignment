// Command seed loads the demo catalog: lookup tables, ~170 products, sellers,
// offers and encrypted license keys, plus homepage banners and blocks.
//
//	go run ./cmd/seed            # seed an empty database; if already seeded, only sync cover URLs
//	go run ./cmd/seed --reset    # wipe ALL data (orders and users too) and reseed
//
// It refuses to run against Neon unless --allow-remote is given, so the
// production database is seeded once, on purpose.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"eneba-marketplace/backend/internal/config"
	"eneba-marketplace/backend/internal/db"
	"eneba-marketplace/backend/internal/keys"
	"eneba-marketplace/backend/internal/search"
)

func main() {
	reset := flag.Bool("reset", false, "delete all data (including users and orders) before seeding")
	allowRemote := flag.Bool("allow-remote", false, "allow seeding a Neon database")
	flag.Parse()

	if err := run(*reset, *allowRemote); err != nil {
		slog.Error("seed failed", "err", err)
		os.Exit(1)
	}
}

func run(reset, allowRemote bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if config.IsRemoteNeon(cfg.DatabaseURL) && !allowRemote {
		return fmt.Errorf("DATABASE_URL points at Neon; pass --allow-remote if you really mean to seed production")
	}
	cipher, err := keys.NewCipher(cfg.KeyEncryptionKey)
	if err != nil {
		return err
	}

	ctx := context.Background()
	log := slog.Default()
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool, log); err != nil {
		return err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	if reset {
		if _, err := tx.Exec(ctx, `TRUNCATE platforms, regions, genres, products, product_genres, sellers,
			offers, users, orders, order_items, license_keys, payment_events, banners, homepage_blocks
			RESTART IDENTITY CASCADE`); err != nil {
			return fmt.Errorf("reset: %w", err)
		}
		log.Info("database wiped")
	} else {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM products`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			// Keep existing data (users, orders) and only bring cover URLs up to date.
			g := newGenerator(cipher)
			if err := g.build(); err != nil {
				return err
			}
			updated, err := g.syncCovers(ctx, tx)
			if err != nil {
				return err
			}
			if err := tx.Commit(ctx); err != nil {
				return err
			}
			log.Info("already seeded; cover URLs synced (use --reset to reseed)", "products", n, "covers_updated", updated)
			return nil
		}
	}

	g := newGenerator(cipher)
	if err := g.build(); err != nil {
		return err
	}
	if err := g.write(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	log.Info("seed complete",
		"products", len(g.products), "offers", len(g.offers), "keys", len(g.keys),
		"sellers", len(sellers), "banners", len(banners), "blocks", len(homepageBlocks))
	return nil
}

// ---------------------------------------------------------------------------
// Generation (deterministic: the same seed always yields the same catalog)
// ---------------------------------------------------------------------------

type generator struct {
	r      *rand.Rand
	cipher *keys.Cipher

	platformID map[string]int16
	regionID   map[string]int16
	genreID    map[string]int16

	products      [][]any
	productGenres [][]any
	offers        [][]any
	keys          [][]any
	slugs         map[string]bool
}

func newGenerator(c *keys.Cipher) *generator {
	g := &generator{
		r:          rand.New(rand.NewPCG(2027, 42)),
		cipher:     c,
		platformID: map[string]int16{},
		regionID:   map[string]int16{},
		genreID:    map[string]int16{},
		slugs:      map[string]bool{},
	}
	for i, p := range platforms {
		g.platformID[p.slug] = int16(i + 1)
	}
	for i, r := range regions {
		g.regionID[r.slug] = int16(i + 1)
	}
	for i, ge := range genres {
		g.genreID[ge.slug] = int16(i + 1)
	}
	return g
}

type listing struct{ platform, region string }

// variants picks 2–3 platform/region listings for a title, Eneba-style
// (each platform and region is its own product page).
func (g *generator) variants(t title, min, spread int) []listing {
	want := min + g.r.IntN(spread)
	var primary, secondary []listing
	for _, p := range t.platforms {
		if consolePlatforms[p] {
			primary = append(primary, listing{p, "europe"})
			secondary = append(secondary, listing{p, []string{"north-america", "united-kingdom"}[g.r.IntN(2)]})
		} else {
			first, second := "global", "europe"
			if g.r.IntN(10) < 3 {
				first, second = second, first
			}
			primary = append(primary, listing{p, first})
			secondary = append(secondary, listing{p, second})
		}
	}
	all := append(primary, secondary...)
	if want > len(all) {
		want = len(all)
	}
	return all[:want]
}

func (g *generator) build() error {
	var id int64
	for _, t := range games {
		for _, v := range g.variants(t, 2, 2) {
			id++
			if err := g.addProduct(id, t, v, "game"); err != nil {
				return err
			}
		}
	}
	for _, t := range dlcs {
		for _, v := range g.variants(t, 1, 2) {
			id++
			if err := g.addProduct(id, t, v, "dlc"); err != nil {
				return err
			}
		}
	}
	for _, c := range cards {
		id++
		t := title{name: c.name, msrpCents: c.faceCents, blurb: c.blurb}
		if err := g.addProduct(id, t, listing{c.platform, c.region}, c.kind); err != nil {
			return err
		}
	}
	return nil
}

func (g *generator) addProduct(id int64, t title, l listing, kind string) error {
	name := t.name
	if kind == "game" || kind == "dlc" {
		name = fmt.Sprintf("%s %s %s", t.name, platformLabel[l.platform], regionLabel[l.region])
	} else if l.region != "global" {
		name = fmt.Sprintf("%s %s", t.name, regionLabel[l.region])
	}
	slug := strings.ReplaceAll(search.Normalize(name), " ", "-")
	if g.slugs[slug] {
		return fmt.Errorf("duplicate slug %q", slug)
	}
	g.slugs[slug] = true

	var released any
	if t.released != "" {
		d, err := time.Parse(time.DateOnly, t.released)
		if err != nil {
			return fmt.Errorf("%s: %w", t.name, err)
		}
		released = d
	}

	platformName := ""
	for _, p := range platforms {
		if p.slug == l.platform {
			platformName = p.name
		}
	}
	desc := fmt.Sprintf("%s\n\nThis is a digital key for %s, region: %s. Check the region and platform before you buy. "+
		"The key is shown on your order page right after payment.", t.blurb, platformName, regionLabel[l.region])

	var cover any // NULL: the frontend draws a generated cover
	if url, ok := coverURLs[t.name]; ok && (kind == "game" || kind == "dlc") {
		cover = url
	}

	g.products = append(g.products, []any{
		id, slug, name, search.Normalize(name), desc, kind,
		g.platformID[l.platform], g.regionID[l.region], cover, released, g.r.IntN(1000),
	})
	for _, ge := range t.genres {
		g.productGenres = append(g.productGenres, []any{id, g.genreID[ge]})
	}
	return g.addOffers(id, t.msrpCents, kind, l.platform)
}

func (g *generator) addOffers(productID int64, msrp int, kind, platform string) error {
	n := 2 + g.r.IntN(4) // 2–5 sellers
	// how cheap this product trades overall
	market := 0.40 + g.r.Float64()*0.45
	if kind == "gift_card" || kind == "subscription" {
		market = 0.90 + g.r.Float64()*0.08
	}
	for _, si := range g.r.Perm(len(sellers))[:n] {
		price := int(float64(msrp) * market * (0.94 + g.r.Float64()*0.12))
		price = max(price/10*10+9, 99) // prices end in 9 cents
		var original any = int32(msrp)
		if price >= msrp {
			original = nil
		}
		offerID := int64(len(g.offers) + 1)
		g.offers = append(g.offers, []any{offerID, productID, int32(si + 1), int32(price), original, "EUR"})

		if err := g.addKeys(offerID, platform); err != nil {
			return err
		}
	}
	return nil
}

func (g *generator) addKeys(offerID int64, platform string) error {
	var count int
	switch roll := g.r.IntN(100); {
	case roll < 4:
		count = 0 // sold out
	case roll < 14:
		count = 1 + g.r.IntN(2) // nearly sold out: shows the low-stock and race cases
	default:
		count = 3 + g.r.IntN(13)
	}
	groups, size := 4, 4
	switch platform {
	case "steam":
		groups, size = 3, 5
	case "xbox":
		groups, size = 5, 5
	}
	for range count {
		enc, err := g.cipher.Encrypt(keys.GenerateCode(groups, size))
		if err != nil {
			return err
		}
		g.keys = append(g.keys, []any{int64(len(g.keys) + 1), offerID, enc})
	}
	return nil
}

// ---------------------------------------------------------------------------
// Writing: COPY for the big tables, plain INSERTs for the small ones
// ---------------------------------------------------------------------------

func (g *generator) write(ctx context.Context, tx pgx.Tx) error {
	for table, rows := range map[string][]lookup{"platforms": platforms, "regions": regions, "genres": genres} {
		data := make([][]any, len(rows))
		for i, r := range rows {
			data[i] = []any{int16(i + 1), r.slug, r.name}
		}
		if err := copyRows(ctx, tx, table, []string{"id", "slug", "name"}, data); err != nil {
			return err
		}
	}

	for i, s := range sellers {
		if _, err := tx.Exec(ctx, `INSERT INTO sellers (id, name, rating, sales_count) VALUES ($1, $2, $3, $4)`,
			int32(i+1), s.name, s.rating, int32(s.sales)); err != nil {
			return fmt.Errorf("sellers: %w", err)
		}
	}

	steps := []struct {
		table string
		cols  []string
		rows  [][]any
	}{
		{"products", []string{"id", "slug", "name", "name_normalized", "description", "type",
			"platform_id", "region_id", "cover_url", "release_date", "popularity"}, g.products},
		{"product_genres", []string{"product_id", "genre_id"}, g.productGenres},
		{"offers", []string{"id", "product_id", "seller_id", "price_cents", "original_price_cents", "currency"}, g.offers},
		{"license_keys", []string{"id", "offer_id", "code_encrypted"}, g.keys},
	}
	for _, s := range steps {
		if err := copyRows(ctx, tx, s.table, s.cols, s.rows); err != nil {
			return err
		}
	}

	for i, b := range banners {
		if _, err := tx.Exec(ctx, `INSERT INTO banners (title, subtitle, link_url, position) VALUES ($1, $2, $3, $4)`,
			b.title, b.subtitle, b.link, int32(i)); err != nil {
			return fmt.Errorf("banners: %w", err)
		}
	}
	for i, b := range homepageBlocks {
		if _, err := tx.Exec(ctx, `INSERT INTO homepage_blocks (position, type, title, config) VALUES ($1, $2, $3, $4::jsonb)`,
			int32(i), b.typ, b.title, b.config); err != nil {
			return fmt.Errorf("homepage_blocks: %w", err)
		}
	}

	// Rows were copied with explicit ids, so move each identity sequence past them.
	for _, t := range []string{"platforms", "regions", "genres", "sellers", "products", "offers", "license_keys"} {
		if _, err := tx.Exec(ctx, fmt.Sprintf(
			`SELECT setval(pg_get_serial_sequence('%[1]s', 'id'), (SELECT max(id) FROM %[1]s))`, t)); err != nil {
			return fmt.Errorf("setval %s: %w", t, err)
		}
	}
	return nil
}

// syncCovers sets cover_url on an already-seeded database, matching products by
// slug (the generator is deterministic, so it rebuilds the same slugs). It is a
// single UPDATE, cheap enough to run against Neon, and touches only rows whose
// cover actually changed.
func (g *generator) syncCovers(ctx context.Context, tx pgx.Tx) (int64, error) {
	slugs := make([]string, len(g.products))
	covers := make([]*string, len(g.products))
	for i, p := range g.products {
		slugs[i] = p[1].(string)
		if url, ok := p[8].(string); ok {
			covers[i] = &url
		}
	}
	tag, err := tx.Exec(ctx, `
		UPDATE products p SET cover_url = c.cover_url
		FROM unnest($1::text[], $2::text[]) AS c(slug, cover_url)
		WHERE p.slug = c.slug AND p.cover_url IS DISTINCT FROM c.cover_url`, slugs, covers)
	if err != nil {
		return 0, fmt.Errorf("sync covers: %w", err)
	}
	return tag.RowsAffected(), nil
}

func copyRows(ctx context.Context, tx pgx.Tx, table string, cols []string, rows [][]any) error {
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{table}, cols, pgx.CopyFromRows(rows)); err != nil {
		return fmt.Errorf("copy %s: %w", table, err)
	}
	return nil
}

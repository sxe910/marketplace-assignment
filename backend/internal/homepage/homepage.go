// Package homepage serves the homepage layout and the data of each block.
// The layout lives in the homepage_blocks table; each block type has a
// BlockProvider that fetches its data from its own source. Adding a block of
// an existing type, reordering or disabling one is a database change only.
package homepage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"eneba-marketplace/backend/internal/cache"
	"eneba-marketplace/backend/internal/catalog"
	"eneba-marketplace/backend/internal/db"
	"eneba-marketplace/backend/internal/httpx"
)

// BlockProvider fetches the data for one block type. config is the block's
// JSON config from homepage_blocks.
type BlockProvider interface {
	Type() string
	Fetch(ctx context.Context, config json.RawMessage) (any, error)
}

type Registry map[string]BlockProvider

func NewRegistry(providers ...BlockProvider) Registry {
	r := Registry{}
	for _, p := range providers {
		r[p.Type()] = p
	}
	return r
}

// ---------------------------------------------------------------------------
// Providers
// ---------------------------------------------------------------------------

type railConfig struct {
	Limit int `json:"limit"`
}

func parseLimit(raw json.RawMessage, def, max int) (int, error) {
	var c railConfig
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &c); err != nil {
			return 0, fmt.Errorf("block config: %w", err)
		}
	}
	if c.Limit <= 0 {
		return def, nil
	}
	return min(c.Limit, max), nil
}

type Banner struct {
	ID       int32   `json:"id"`
	Title    string  `json:"title"`
	Subtitle string  `json:"subtitle"`
	ImageURL *string `json:"image_url"`
	LinkURL  string  `json:"link_url"`
}

// BannerProvider: active rows of the banners table.
type BannerProvider struct{ q *db.Queries }

func (BannerProvider) Type() string { return "banner" }

func (p BannerProvider) Fetch(ctx context.Context, config json.RawMessage) (any, error) {
	limit, err := parseLimit(config, 5, 10)
	if err != nil {
		return nil, err
	}
	rows, err := p.q.ListActiveBanners(ctx, int32(limit))
	if err != nil {
		return nil, err
	}
	items := make([]Banner, 0, len(rows))
	for _, b := range rows {
		var img *string
		if b.ImageUrl.Valid {
			img = &b.ImageUrl.String
		}
		items = append(items, Banner{ID: b.ID, Title: b.Title, Subtitle: b.Subtitle, ImageURL: img, LinkURL: b.LinkUrl})
	}
	return map[string]any{"items": items}, nil
}

// ProductRailProvider: a row of products from the catalog, chosen by a
// catalog query (biggest discounts, best sellers, newest…).
type ProductRailProvider struct {
	typ   string
	store *catalog.Store
	query catalog.ProductQuery
}

func (p ProductRailProvider) Type() string { return p.typ }

func (p ProductRailProvider) Fetch(ctx context.Context, config json.RawMessage) (any, error) {
	limit, err := parseLimit(config, 12, 24)
	if err != nil {
		return nil, err
	}
	q := p.query
	q.Page, q.PerPage = 1, limit
	items, err := p.store.List(ctx, q)
	if err != nil {
		return nil, err
	}
	return map[string]any{"items": items}, nil
}

// DefaultRegistry wires the four block types from the plan.
func DefaultRegistry(q *db.Queries, store *catalog.Store) Registry {
	return NewRegistry(
		BannerProvider{q: q},
		// Offers with the biggest discount.
		ProductRailProvider{typ: "deals", store: store,
			query: catalog.ProductQuery{Sort: catalog.SortDiscount, InStock: true, OnlyDiscounted: true}},
		// Paid order items in the last 30 days; ties (and a new shop with no
		// sales yet) fall back to the seeded popularity.
		ProductRailProvider{typ: "best-sellers", store: store,
			query: catalog.ProductQuery{Sort: catalog.SortBestSelling, InStock: true}},
		// By release date, released titles only.
		ProductRailProvider{typ: "new-releases", store: store,
			query: catalog.ProductQuery{Sort: catalog.SortNewest, InStock: true, ReleasedOnly: true}},
	)
}

// ---------------------------------------------------------------------------
// HTTP
// ---------------------------------------------------------------------------

type BlockRef struct {
	ID       int32  `json:"id"`
	Type     string `json:"type"`
	Title    string `json:"title"`
	Endpoint string `json:"endpoint"`
}

// Both caches last 60 s: repeat homepage views don't reach the database.
type Handler struct {
	q        *db.Queries
	registry Registry
	log      *slog.Logger
	layout   *cache.TTL[struct{}, []BlockRef]
	blocks   *cache.TTL[int32, any]
}

func NewHandler(q *db.Queries, registry Registry, log *slog.Logger) *Handler {
	return &Handler{
		q: q, registry: registry, log: log,
		layout: cache.New[struct{}, []BlockRef](60 * time.Second),
		blocks: cache.New[int32, any](60 * time.Second),
	}
}

// GET /api/homepage — the enabled blocks, in order, each with the endpoint
// its data comes from.
func (h *Handler) Layout(w http.ResponseWriter, r *http.Request) {
	blocks, err := h.layout.GetOrLoad(r.Context(), struct{}{}, func(ctx context.Context) ([]BlockRef, error) {
		rows, err := h.q.ListEnabledBlocks(ctx)
		if err != nil {
			return nil, err
		}
		out := make([]BlockRef, 0, len(rows))
		for _, b := range rows {
			if _, ok := h.registry[b.Type]; !ok {
				h.log.Warn("homepage block has no provider, skipped", "block", b.ID, "type", b.Type)
				continue
			}
			out = append(out, BlockRef{ID: b.ID, Type: b.Type, Title: b.Title, Endpoint: "/api/blocks/" + strconv.Itoa(int(b.ID))})
		}
		return out, nil
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"blocks": blocks})
}

var errBlockNotFound = httpx.NotFound("block not found")

// GET /api/blocks/{id}
func (h *Handler) Block(w http.ResponseWriter, r *http.Request) {
	id64, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 32)
	if err != nil {
		httpx.WriteError(w, r, errBlockNotFound)
		return
	}
	id := int32(id64)
	data, err := h.blocks.GetOrLoad(r.Context(), id, func(ctx context.Context) (any, error) {
		b, err := h.q.GetEnabledBlock(ctx, id)
		if errors.Is(err, db.ErrNoRows) {
			return nil, errBlockNotFound
		}
		if err != nil {
			return nil, err
		}
		p, ok := h.registry[b.Type]
		if !ok {
			return nil, errBlockNotFound
		}
		return p.Fetch(ctx, b.Config)
	})
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	httpx.WriteJSON(w, http.StatusOK, data)
}

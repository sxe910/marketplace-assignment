// Package catalog serves products, offers and the lookup tables behind the
// store filters.
package catalog

import (
	"context"
	"net/http"
	"time"

	"eneba-marketplace/backend/internal/cache"
	"eneba-marketplace/backend/internal/db"
	"eneba-marketplace/backend/internal/httpx"
)

type Lookup struct {
	ID   int16  `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type Lookups struct {
	Platforms []Lookup `json:"platforms"`
	Regions   []Lookup `json:"regions"`
	Genres    []Lookup `json:"genres"`
}

type Handler struct {
	q       *db.Queries
	store   *Store
	lookups *cache.TTL[struct{}, Lookups]
	// Keyed by the filters (not sort or page): paging through results or
	// re-sorting them doesn't recount facets.
	stats   *cache.TTL[string, Stats]
	suggest *cache.TTL[string, []Suggestion]
}

func NewHandler(q *db.Queries, store *Store) *Handler {
	return &Handler{
		q:       q,
		store:   store,
		lookups: cache.New[struct{}, Lookups](10 * time.Minute),
		stats:   cache.NewBounded[string, Stats](30*time.Second, 2000),
		suggest: cache.NewBounded[string, []Suggestion](60*time.Second, 2000),
	}
}

// GET /api/lookups
func (h *Handler) Lookups(w http.ResponseWriter, r *http.Request) {
	l, err := h.lookups.GetOrLoad(r.Context(), struct{}{}, h.loadLookups)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=600")
	httpx.WriteJSON(w, http.StatusOK, l)
}

func (h *Handler) loadLookups(ctx context.Context) (Lookups, error) {
	var l Lookups
	platforms, err := h.q.ListPlatforms(ctx)
	if err != nil {
		return l, err
	}
	regions, err := h.q.ListRegions(ctx)
	if err != nil {
		return l, err
	}
	genres, err := h.q.ListGenres(ctx)
	if err != nil {
		return l, err
	}
	for _, p := range platforms {
		l.Platforms = append(l.Platforms, Lookup{p.ID, p.Slug, p.Name})
	}
	for _, r := range regions {
		l.Regions = append(l.Regions, Lookup{r.ID, r.Slug, r.Name})
	}
	for _, g := range genres {
		l.Genres = append(l.Genres, Lookup{g.ID, g.Slug, g.Name})
	}
	return l, nil
}

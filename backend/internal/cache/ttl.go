// Package cache is a tiny in-memory TTL cache. It keeps repeat page views
// (homepage, facets, lookup tables) from reaching the database, which saves
// Neon compute time and egress.
package cache

import (
	"context"
	"sync"
	"time"
)

type entry[V any] struct {
	value   V
	expires time.Time
}

type TTL[K comparable, V any] struct {
	ttl   time.Duration
	max   int // 0 = unbounded
	mu    sync.Mutex
	items map[K]entry[V]
	now   func() time.Time
}

func New[K comparable, V any](ttl time.Duration) *TTL[K, V] {
	return &TTL[K, V]{ttl: ttl, items: make(map[K]entry[V]), now: time.Now}
}

// NewBounded is for caches keyed by user input (search text, filter
// combinations): at most max entries are kept, so memory stays bounded.
func NewBounded[K comparable, V any](ttl time.Duration, max int) *TTL[K, V] {
	c := New[K, V](ttl)
	c.max = max
	return c
}

func (c *TTL[K, V]) Get(key K) (V, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[key]
	if !ok || c.now().After(e.expires) {
		delete(c.items, key)
		var zero V
		return zero, false
	}
	return e.value, true
}

func (c *TTL[K, V]) Set(key K, value V) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.items[key]; !exists && c.max > 0 && len(c.items) >= c.max {
		now := c.now()
		for k, e := range c.items {
			if now.After(e.expires) {
				delete(c.items, k)
			}
		}
		if len(c.items) >= c.max {
			clear(c.items) // simplest fair eviction; it's only a cache
		}
	}
	c.items[key] = entry[V]{value: value, expires: c.now().Add(c.ttl)}
}

// GetOrLoad returns the cached value or calls load and caches its result.
// Errors are not cached.
func (c *TTL[K, V]) GetOrLoad(ctx context.Context, key K, load func(context.Context) (V, error)) (V, error) {
	if v, ok := c.Get(key); ok {
		return v, nil
	}
	v, err := load(ctx)
	if err != nil {
		return v, err
	}
	c.Set(key, v)
	return v, nil
}

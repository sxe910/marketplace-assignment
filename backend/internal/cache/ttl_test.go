package cache

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestGetOrLoadCachesUntilExpiry(t *testing.T) {
	now := time.Unix(0, 0)
	c := New[string, int](time.Minute)
	c.now = func() time.Time { return now }

	calls := 0
	load := func(context.Context) (int, error) { calls++; return calls, nil }

	for range 3 {
		if v, _ := c.GetOrLoad(context.Background(), "k", load); v != 1 {
			t.Fatalf("got %d, want cached 1", v)
		}
	}
	now = now.Add(61 * time.Second)
	if v, _ := c.GetOrLoad(context.Background(), "k", load); v != 2 {
		t.Fatalf("got %d after expiry, want 2", v)
	}
}

func TestGetOrLoadDoesNotCacheErrors(t *testing.T) {
	c := New[string, int](time.Minute)
	boom := errors.New("boom")
	if _, err := c.GetOrLoad(context.Background(), "k", func(context.Context) (int, error) { return 0, boom }); err != boom {
		t.Fatalf("err = %v", err)
	}
	if _, ok := c.Get("k"); ok {
		t.Fatal("error result was cached")
	}
}

func TestBoundedCacheNeverExceedsMax(t *testing.T) {
	c := NewBounded[int, int](time.Minute, 3)
	for i := range 10 {
		c.Set(i, i)
		if n := len(c.items); n > 3 {
			t.Fatalf("after %d sets the cache holds %d entries, max 3", i+1, n)
		}
	}
	if v, ok := c.Get(9); !ok || v != 9 {
		t.Fatal("the newest entry must survive eviction")
	}
}

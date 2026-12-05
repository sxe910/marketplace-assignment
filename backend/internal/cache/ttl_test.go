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

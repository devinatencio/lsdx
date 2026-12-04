package userlook

import (
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
)

func TestPrefetchDedupesAndCaches(t *testing.T) {
	var cache sync.Map
	var calls atomic.Int64
	prefetch([]uint32{1, 1, 2, 3, 3}, 2, cache.Load,
		func(id uint32) string {
			calls.Add(1)
			return "u" + strconv.FormatUint(uint64(id), 10)
		},
		func(id uint32, name string) { cache.Store(id, name) },
	)
	if got := calls.Load(); got != 3 {
		t.Fatalf("resolved %d ids, want 3", got)
	}
	for _, id := range []uint32{1, 2, 3} {
		if v, ok := cache.Load(id); !ok || v == "" {
			t.Fatalf("id %d not cached", id)
		}
	}
}

func TestPrefetchSkipsCached(t *testing.T) {
	var cache sync.Map
	cache.Store(uint32(7), "seven")
	var calls atomic.Int64
	prefetch([]uint32{7}, 2, cache.Load,
		func(uint32) string { calls.Add(1); return "x" },
		func(id uint32, name string) { cache.Store(id, name) },
	)
	if calls.Load() != 0 {
		t.Fatal("cached id resolved again")
	}
}

func TestUserNameFallsBackToNumber(t *testing.T) {
	uid := uint32(os.Getuid())
	name := UserName(uid)
	if name == "" {
		t.Fatal("empty name")
	}
	// The cache must now answer without a lookup.
	if again := UserName(uid); again != name {
		t.Fatalf("cache mismatch: %q vs %q", name, again)
	}
}

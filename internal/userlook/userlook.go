package userlook

import (
	"os/user"
	"strconv"
	"sync"
)

var (
	userCache  sync.Map // uint32 -> string
	groupCache sync.Map // uint32 -> string
)

// UserName resolves a UID to a name, falling back to the number. Results are
// cached because a 10k-entry listing usually has a handful of distinct UIDs
// and directory-service lookups are expensive.
//
// os/user lookups are safe to run concurrently: the cgo backend uses
// getpwuid_r/getgrgid_r and the pure-Go backend parses files without shared
// mutable state.
func UserName(uid uint32) string {
	if v, ok := userCache.Load(uid); ok {
		return v.(string)
	}
	name := lookupUser(uid)
	userCache.Store(uid, name)
	return name
}

// GroupName resolves a GID to a name, falling back to the number.
func GroupName(gid uint32) string {
	if v, ok := groupCache.Load(gid); ok {
		return v.(string)
	}
	name := lookupGroup(gid)
	groupCache.Store(gid, name)
	return name
}

func lookupUser(uid uint32) string {
	num := strconv.FormatUint(uint64(uid), 10)
	if u, err := user.LookupId(num); err == nil && u.Username != "" {
		return u.Username
	}
	return num
}

func lookupGroup(gid uint32) string {
	num := strconv.FormatUint(uint64(gid), 10)
	if g, err := user.LookupGroupId(num); err == nil && g.Name != "" {
		return g.Name
	}
	return num
}

// Prefetch resolves distinct UIDs and GIDs in parallel before rendering. The
// common single-owner case starts two lookups at once; directories owned by
// many users share a small worker pool. Missing entries are cached as numbers,
// so later rendering never blocks on a lookup.
func Prefetch(users, groups []uint32, workers int) {
	if workers <= 0 {
		workers = 8
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		prefetch(users, workers, userCache.Load, func(uid uint32) string { return lookupUser(uid) }, func(uid uint32, name string) { userCache.Store(uid, name) })
	}()
	go func() {
		defer wg.Done()
		prefetch(groups, workers, groupCache.Load, func(gid uint32) string { return lookupGroup(gid) }, func(gid uint32, name string) { groupCache.Store(gid, name) })
	}()
	wg.Wait()
}

func prefetch(ids []uint32, workers int, load func(any) (any, bool), resolve func(uint32) string, store func(uint32, string)) {
	// Deduplicate and skip already-resolved IDs.
	seen := make(map[uint32]struct{}, len(ids))
	todo := make([]uint32, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		if _, ok := load(id); ok {
			continue
		}
		todo = append(todo, id)
	}
	if len(todo) == 0 {
		return
	}
	if workers > len(todo) {
		workers = len(todo)
	}
	jobs := make(chan uint32)
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for id := range jobs {
				store(id, resolve(id))
			}
		}()
	}
	for _, id := range todo {
		jobs <- id
	}
	close(jobs)
	wg.Wait()
}

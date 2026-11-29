package router

import (
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"cms/pkg/manifest"
)

// manifestCache loads and caches build manifest data per tenant slug.
// It prefers manifest.v2.json and falls back to legacy manifest.json.
type manifestCache struct {
	mu         sync.RWMutex
	entries    map[string]*manifestCacheEntry
	ttl        time.Duration
	publicRoot string
}

type manifestCacheEntry struct {
	manifest  *manifest.Manifest
	expiresAt time.Time
	modTime   time.Time
}

func newManifestCache(publicRoot string, ttl time.Duration) *manifestCache {
	return &manifestCache{
		entries:    make(map[string]*manifestCacheEntry),
		ttl:        ttl,
		publicRoot: publicRoot,
	}
}

// get returns the cached manifest for a tenant slug, reloading if expired OR if
// the on-disk manifest changed since it was cached (builds run in another process,
// so a new build must not wait out the TTL before it is served).
func (c *manifestCache) get(slug string) *manifest.Manifest {
	c.mu.RLock()
	e, ok := c.entries[slug]
	c.mu.RUnlock()
	if ok && time.Now().Before(e.expiresAt) {
		if mt, has := manifestFileModTime(filepath.Join(c.publicRoot, "@"+slug)); !has || !mt.After(e.modTime) {
			return e.manifest
		}
	}
	return c.reload(slug)
}

// manifestFileModTime returns the modification time of the manifest the router
// would load (v2 preferred, legacy fallback).
func manifestFileModTime(dir string) (time.Time, bool) {
	for _, name := range []string{"manifest.v2.json", "manifest.json"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return info.ModTime(), true
		}
	}
	return time.Time{}, false
}

// reload reads the current build manifest from disk and updates the cache.
func (c *manifestCache) reload(slug string) *manifest.Manifest {
	dir := filepath.Join(c.publicRoot, "@"+slug)
	m, err := manifest.LoadFromDir(dir)
	if err != nil {
		log.Printf("[router] manifest load failed for %q: %v", slug, err)
		// Cache the nil result briefly to avoid disk hammering
		c.mu.Lock()
		c.entries[slug] = &manifestCacheEntry{
			manifest:  nil,
			expiresAt: time.Now().Add(5 * time.Second),
		}
		c.mu.Unlock()
		return nil
	}

	mt, _ := manifestFileModTime(dir)
	c.mu.Lock()
	c.entries[slug] = &manifestCacheEntry{
		manifest:  m,
		expiresAt: time.Now().Add(c.ttl),
		modTime:   mt,
	}
	c.mu.Unlock()
	return m
}

// invalidate removes a tenant's cached manifest, forcing reload on next access.
func (c *manifestCache) invalidate(slug string) {
	c.mu.Lock()
	delete(c.entries, slug)
	c.mu.Unlock()
}

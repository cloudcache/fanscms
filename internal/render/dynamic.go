package render

// dynamic.go — On-demand page rendering for authenticated requests.
//
// The static SSG pipeline (SSGBuilder.Build) pre-renders all pages to disk for
// maximum CDN/edge-cache efficiency.  However, paid content pages need a
// user-aware version:
//
//   - anonymous / free-tier users → blurred HTML (CTA visible, paid blocks obscured)
//   - subscribed users (tier ≥ required) → full HTML
//
// DynamicRenderer handles this second layer.  It is called by the HTTP router
// when a user visits a protected page after authentication.  It uses the same
// template engine and content loading pipeline as SSGBuilder but renders to a
// string (never writes to disk) and caches results by (contentID, tierLevel)
// with a configurable TTL.
//
// Typical usage in the router layer:
//
//	dynRenderer := render.NewDynamicRenderer(builder, render.DefaultDynamicRendererConfig())
//	result, err := dynRenderer.Render(render.DynamicRenderRequest{
//	    Content:       contentRecord,
//	    Site:          siteCtx,
//	    UserTierLevel: user.TierLevel, // 0 = free / anonymous
//	})
//	if err != nil { ... }
//	w.Write([]byte(result.HTML))

import (
	"fmt"
	"sync"
	"time"

	"cms/internal/template"
)

// ---------------------------------------------------------------------------
// Configuration
// ---------------------------------------------------------------------------

// DynamicRendererConfig holds tuneable parameters for DynamicRenderer.
type DynamicRendererConfig struct {
	// CacheTTL controls how long a rendered HTML result is retained.
	// The cache key is (contentID, userTierLevel) so different tiers get
	// independent entries.  Zero disables caching (render on every request).
	CacheTTL time.Duration

	// MaxCacheEntries is the maximum number of (contentID, tier) pairs to
	// keep in memory.  When the limit is reached the oldest half is evicted.
	// 0 means no limit (use with care in high-cardinality tenant environments).
	MaxCacheEntries int
}

// DefaultDynamicRendererConfig returns sensible production defaults.
func DefaultDynamicRendererConfig() DynamicRendererConfig {
	return DynamicRendererConfig{
		CacheTTL:        5 * time.Minute,
		MaxCacheEntries: 2000,
	}
}

// ---------------------------------------------------------------------------
// Request / Result
// ---------------------------------------------------------------------------

// DynamicRenderRequest describes a single on-demand render call.
type DynamicRenderRequest struct {
	// Content is the full content record to render.
	Content ContentRecord

	// Site is the pre-built SiteContext for this tenant/site.
	// It must be populated (menus, page index, taxonomies, etc.) before
	// calling Render.  The caller typically caches it alongside the SSGBuilder.
	Site *template.SiteContext

	// UserTierLevel is the numeric access level of the requesting user.
	//   0   → anonymous or free-tier (show blurred/CTA version for paid blocks)
	//   ≥1  → subscribed; blocks requiring a tier ≤ UserTierLevel are shown
	//
	// The SSG pre-build determines the RequiredTierLevel for each page;
	// DynamicRenderer resolves access by comparing UserTierLevel against it.
	UserTierLevel uint

	// AllContents is the full content slice used for prev/next navigation links.
	// May be nil or empty when navigation links are not needed.
	AllContents []ContentRecord
}

// DynamicRenderResult holds the outcome of a render call.
type DynamicRenderResult struct {
	// HTML is the fully rendered page HTML.
	HTML string

	// Blurred is true when paid blocks were replaced by CTA / blur HTML
	// because UserTierLevel was insufficient.
	Blurred bool

	// Cached indicates whether this result was served from the in-process cache.
	Cached bool

	// RenderTime is the wall-clock time spent rendering (0 for cached hits).
	RenderTime time.Duration
}

// ---------------------------------------------------------------------------
// DynamicRenderer
// ---------------------------------------------------------------------------

// DynamicRenderer renders content pages on-demand for authenticated requests.
type DynamicRenderer struct {
	builder *SSGBuilder
	cfg     DynamicRendererConfig

	mu    sync.RWMutex
	cache map[string]*dynCacheEntry
}

type dynCacheEntry struct {
	result    DynamicRenderResult
	expiresAt time.Time
}

// NewDynamicRenderer creates a DynamicRenderer wrapping the given SSGBuilder.
// The builder's template engine and content loading infrastructure are reused
// for every Render call.  Pass render.DefaultDynamicRendererConfig() for
// production-ready defaults.
func NewDynamicRenderer(builder *SSGBuilder, cfg DynamicRendererConfig) *DynamicRenderer {
	return &DynamicRenderer{
		builder: builder,
		cfg:     cfg,
		cache:   make(map[string]*dynCacheEntry),
	}
}

// Render returns the HTML for the given content page at the user's access level.
//
// Access logic:
//   - Page-level visibility is "subscribers_only" and UserTierLevel == 0 → blur.
//   - RequiredTier is set and UserTierLevel < required tier level → blur.
//   - Otherwise → full content.
//
// Results are cached by (contentID, userTierLevel) for cfg.CacheTTL.
func (r *DynamicRenderer) Render(req DynamicRenderRequest) (DynamicRenderResult, error) {
	if r.builder == nil {
		return DynamicRenderResult{}, fmt.Errorf("DynamicRenderer: builder not initialised")
	}
	if r.builder.engine == nil {
		return DynamicRenderResult{}, fmt.Errorf("DynamicRenderer: template engine not loaded — call SSGBuilder.Build or initEngine first")
	}

	blurPaid := r.shouldBlur(req.Content, req.UserTierLevel)

	// Cache lookup.
	key := r.cacheKey(req.Content.ID, req.UserTierLevel)
	if r.cfg.CacheTTL > 0 {
		if hit, ok := r.getCache(key); ok {
			cached := hit.result
			cached.Cached = true
			return cached, nil
		}
	}

	start := time.Now()

	// Locate the position of this content in AllContents for prev/next links.
	idx := -1
	for i, c := range req.AllContents {
		if c.ID == req.Content.ID {
			idx = i
			break
		}
	}

	html, err := r.builder.renderPageHTML(req.Site, req.AllContents, idx, req.Content, blurPaid)
	if err != nil {
		return DynamicRenderResult{}, fmt.Errorf("dynamic render %q: %w", req.Content.Slug, err)
	}

	result := DynamicRenderResult{
		HTML:       html,
		Blurred:    blurPaid,
		Cached:     false,
		RenderTime: time.Since(start),
	}

	if r.cfg.CacheTTL > 0 {
		r.setCache(key, result)
	}

	return result, nil
}

// InvalidateContent evicts all cached renders for the given content ID.
// Call this when a content record is published, updated, or deleted so the
// next request triggers a fresh render.
func (r *DynamicRenderer) InvalidateContent(contentID uint64) {
	prefix := fmt.Sprintf("%d:", contentID)
	r.mu.Lock()
	defer r.mu.Unlock()
	for k := range r.cache {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			delete(r.cache, k)
		}
	}
}

// InvalidateAll clears the entire render cache (e.g., after a theme change or
// site config update that affects all pages).
func (r *DynamicRenderer) InvalidateAll() {
	r.mu.Lock()
	r.cache = make(map[string]*dynCacheEntry)
	r.mu.Unlock()
}

// CacheSize returns the current number of entries in the render cache.
func (r *DynamicRenderer) CacheSize() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.cache)
}

// ---------------------------------------------------------------------------
// Access level resolution
// ---------------------------------------------------------------------------

// shouldBlur returns true when the user's tier level is insufficient to view
// the full content of the given record.
func (r *DynamicRenderer) shouldBlur(c ContentRecord, userTierLevel uint) bool {
	// Page-level visibility gate: any protected visibility with no tier access.
	if isPageProtected(c.Visibility) && userTierLevel == 0 {
		return true
	}
	// Tier-level gate from RequiredTier slug.
	if c.RequiredTier != "" {
		if required := r.resolveRequiredTierLevel(c.RequiredTier); required > 0 && userTierLevel < required {
			return true
		}
	}
	return false
}

// resolveRequiredTierLevel looks up the numeric tier level for a tier slug.
// Uses pre-fetched data when available, falls back to a DB query.
// Returns 0 when the tier is unknown (treat as no restriction).
func (r *DynamicRenderer) resolveRequiredTierLevel(tierSlug string) uint {
	b := r.builder
	if b.preFetched != nil && b.preFetched.TierLevels != nil {
		return b.preFetched.TierLevels[tierSlug]
	}
	if b.db != nil && b.tenantID > 0 {
		var level uint
		b.db.Raw(`SELECT COALESCE(tier_level,0) FROM visitor_plans
				WHERE tenant_id = ? AND slug = ? AND status = 'active' LIMIT 1`,
			b.tenantID, tierSlug).Scan(&level)
		return level
	}
	return 0
}

// ---------------------------------------------------------------------------
// Cache helpers
// ---------------------------------------------------------------------------

func (r *DynamicRenderer) cacheKey(contentID uint64, tierLevel uint) string {
	return fmt.Sprintf("%d:%d", contentID, tierLevel)
}

func (r *DynamicRenderer) getCache(key string) (*dynCacheEntry, bool) {
	r.mu.RLock()
	entry, ok := r.cache[key]
	r.mu.RUnlock()
	if !ok {
		return nil, false
	}
	if time.Now().After(entry.expiresAt) {
		r.mu.Lock()
		delete(r.cache, key)
		r.mu.Unlock()
		return nil, false
	}
	return entry, true
}

func (r *DynamicRenderer) setCache(key string, result DynamicRenderResult) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Evict the oldest half when the limit is reached.
	if r.cfg.MaxCacheEntries > 0 && len(r.cache) >= r.cfg.MaxCacheEntries {
		n := len(r.cache) / 2
		i := 0
		for k := range r.cache {
			delete(r.cache, k)
			i++
			if i >= n {
				break
			}
		}
	}

	r.cache[key] = &dynCacheEntry{
		result:    result,
		expiresAt: time.Now().Add(r.cfg.CacheTTL),
	}
}

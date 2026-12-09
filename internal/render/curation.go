package render

import (
	"encoding/json"
	"path/filepath"
	"sort"

	"cms/internal/template"

	"gorm.io/gorm"
)

// curationIndex holds editorial curation data for one build, derived from the
// content_curations table. See docs/reviews/11-rbac-collab-curation-design.md §C.4.
//
// Build-time mechanism (theme-renderable, theme CSS):
//   - The result is applied as per-content PROPERTIES: ordering weight + the
//     featured/recommended/pinned markers, surfaced as front matter (Hugo line)
//     and template params (Go SSG line). Themes render badges/highlights with
//     their own CSS; pinned content floats up via weight-based list ordering.
//   - pinnedScope drives per-term (category/tag) ordering in the Go SSG taxonomy pages.
type curationIndex struct {
	// global params per content (drives front matter / params + weight)
	params map[uint64]CurationParams
	// pinnedGlobal: contentID → sort_order (for Go SSG global list ordering).
	pinnedGlobal map[uint64]int
	// pinnedScope: "category:<slug>" / "tag:<slug>" → contentID → sort_order.
	pinnedScope map[string]map[uint64]int
	// featured / recommended for the optional data file, keyed by scope.
	featured    map[string][]uint64
	recommended map[string][]uint64
}

// CurationParams are the per-content editorial properties applied at build time.
type CurationParams struct {
	Weight      int
	Featured    bool
	Recommended bool
	Pinned      bool
}

func newCurationIndex() *curationIndex {
	return &curationIndex{
		params:       map[uint64]CurationParams{},
		pinnedGlobal: map[uint64]int{},
		pinnedScope:  map[string]map[uint64]int{},
		featured:     map[string][]uint64{},
		recommended:  map[string][]uint64{},
	}
}

type curationRow struct {
	ContentID uint64
	Kind      string
	ScopeType string
	ScopeKey  string
	SortOrder int
}

// queryCurationRows loads creator-owned curation rows for a tenant.
func queryCurationRows(db *gorm.DB, tenantID uint64) []curationRow {
	var rows []curationRow
	if db == nil || tenantID == 0 {
		return rows
	}
	db.Raw(`SELECT content_id, kind, scope_type, scope_key, sort_order
		FROM content_curations
		WHERE owner_type = 'creator' AND tenant_id = ?
		ORDER BY kind, scope_type, scope_key, sort_order, id`, tenantID).Scan(&rows)
	return rows
}

// LoadContentCurationParams returns per-content editorial properties for a tenant.
// Shared by the Go SSG builder and the Hugo content exporter so both lines emit
// the same weight + featured/recommended/pinned params. Only global-scope markers
// become page-level params (scoped pinning is handled per-term during list build).
func LoadContentCurationParams(db *gorm.DB, tenantID uint64) map[uint64]CurationParams {
	out := map[uint64]CurationParams{}
	for _, r := range queryCurationRows(db, tenantID) {
		p := out[r.ContentID]
		switch r.Kind {
		case "featured":
			p.Featured = true
		case "recommended":
			p.Recommended = true
		case "pinned":
			if r.ScopeType == "global" {
				p.Pinned = true
				// weight>0 floats above unpinned (weight 0); lower = earlier.
				if w := r.SortOrder + 1; p.Weight == 0 || w < p.Weight {
					p.Weight = w
				}
			}
		}
		out[r.ContentID] = p
	}
	return out
}

// loadCurations populates b.curations for the current tenant build.
func (b *SSGBuilder) loadCurations() {
	b.curations = newCurationIndex()
	if b.db == nil || b.tenantID == 0 {
		return
	}
	b.curations.params = LoadContentCurationParams(b.db, b.tenantID)
	for _, r := range queryCurationRows(b.db, b.tenantID) {
		switch r.Kind {
		case "pinned":
			switch r.ScopeType {
			case "global":
				b.curations.pinnedGlobal[r.ContentID] = r.SortOrder
			case "category":
				addScopePin(b.curations.pinnedScope, "category:"+r.ScopeKey, r.ContentID, r.SortOrder)
			case "tag":
				addScopePin(b.curations.pinnedScope, "tag:"+r.ScopeKey, r.ContentID, r.SortOrder)
			}
		case "featured":
			k := scopeDataKey(r.ScopeType, r.ScopeKey)
			b.curations.featured[k] = append(b.curations.featured[k], r.ContentID)
		case "recommended":
			k := scopeDataKey(r.ScopeType, r.ScopeKey)
			b.curations.recommended[k] = append(b.curations.recommended[k], r.ContentID)
		}
	}
}

// applyToRecords stamps the curation properties onto content records so they flow
// into PageSummary / ContentContext params and ordering weight.
func (b *SSGBuilder) applyCurationToRecords(records []ContentRecord) {
	if b.curations == nil || len(b.curations.params) == 0 {
		return
	}
	for i := range records {
		if p, ok := b.curations.params[records[i].ID]; ok {
			records[i].Weight = p.Weight
			records[i].Featured = p.Featured
			records[i].Recommended = p.Recommended
			records[i].Pinned = p.Pinned
		}
	}
}

// stampCurationParams sets the curation markers + ordering weight on a single
// page context, so single-page templates can render badges/highlights via theme CSS.
func stampCurationParams(ctx *template.PageContext, c ContentRecord) {
	if ctx == nil {
		return
	}
	if ctx.Params == nil {
		ctx.Params = map[string]interface{}{}
	}
	if c.Weight != 0 {
		ctx.Weight = c.Weight
	}
	if c.Featured {
		ctx.Params["featured"] = true
	}
	if c.Recommended {
		ctx.Params["recommended"] = true
	}
	if c.Pinned {
		ctx.Params["pinned"] = true
	}
}

func addScopePin(m map[string]map[uint64]int, key string, cid uint64, order int) {
	if m[key] == nil {
		m[key] = map[uint64]int{}
	}
	m[key][cid] = order
}

func scopeDataKey(scopeType, scopeKey string) string {
	switch scopeType {
	case "category":
		return "cat:" + scopeKey
	case "tag":
		return "tag:" + scopeKey
	default:
		return "global"
	}
}

// sortByWeight orders content using Hugo list semantics: pages with Weight>0
// float to the top (ascending weight), then the rest by published date desc.
// Reads the per-record Weight (set from curation), so it works in every build
// mode including prefetched builds where the curation map is unavailable.
func sortByWeight(contents []ContentRecord) {
	sort.SliceStable(contents, func(i, j int) bool {
		wi, wj := contents[i].Weight, contents[j].Weight
		pi, pj := wi > 0, wj > 0
		if pi != pj {
			return pi // weighted (pinned) first
		}
		if pi && pj && wi != wj {
			return wi < wj
		}
		return timeVal(contents[i].PublishedAt).After(timeVal(contents[j].PublishedAt))
	})
}

// sortByPin orders content so pinned items (per the scope pin map) come first by
// ascending sort_order, then the rest by published date desc. nil map → date desc.
func sortByPin(contents []ContentRecord, pin map[uint64]int) {
	sort.SliceStable(contents, func(i, j int) bool {
		wi, oki := pin[contents[i].ID]
		wj, okj := pin[contents[j].ID]
		if oki != okj {
			return oki
		}
		if oki && okj && wi != wj {
			return wi < wj
		}
		return timeVal(contents[i].PublishedAt).After(timeVal(contents[j].PublishedAt))
	})
}

type curationCard struct {
	Title      string `json:"title"`
	URL        string `json:"url"`
	Excerpt    string `json:"excerpt,omitempty"`
	CoverImage string `json:"cover_image,omitempty"`
}

// writeCurationData emits an optional data/curations.json + .Site.Data.curations
// for themes that want explicit "top picks" widgets. Primary rendering is via the
// per-page params/weight; this file is supplementary.
func (b *SSGBuilder) writeCurationData(site *template.SiteContext, contents []ContentRecord) error {
	if b.curations == nil {
		return nil
	}
	byID := make(map[uint64]ContentRecord, len(contents))
	for _, c := range contents {
		byID[c.ID] = c
	}
	card := func(cid uint64) (curationCard, bool) {
		c, ok := byID[cid]
		if !ok {
			return curationCard{}, false
		}
		return curationCard{Title: c.Title, URL: "/" + c.Slug + "/", Excerpt: c.Excerpt, CoverImage: c.CoverImage}, true
	}
	cardsFor := func(src map[string][]uint64) map[string][]curationCard {
		out := map[string][]curationCard{}
		for key, ids := range src {
			for _, cid := range ids {
				if cc, ok := card(cid); ok {
					out[key] = append(out[key], cc)
				}
			}
		}
		return out
	}

	pinned := map[string][]curationCard{}
	for _, cid := range sortedByOrder(b.curations.pinnedGlobal) {
		if cc, ok := card(cid); ok {
			pinned["global"] = append(pinned["global"], cc)
		}
	}
	for key, m := range b.curations.pinnedScope {
		for _, cid := range sortedByOrder(m) {
			if cc, ok := card(cid); ok {
				pinned[remapPinKey(key)] = append(pinned[remapPinKey(key)], cc)
			}
		}
	}

	payload := map[string]interface{}{
		"featured":    cardsFor(b.curations.featured),
		"recommended": cardsFor(b.curations.recommended),
		"pinned":      pinned,
	}
	if site != nil {
		if site.Data == nil {
			site.Data = map[string]interface{}{}
		}
		site.Data["curations"] = payload
	}
	buf, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(b.outputDir, "data", "curations.json"), string(buf))
}

func remapPinKey(k string) string {
	if len(k) > 9 && k[:9] == "category:" {
		return "cat:" + k[9:]
	}
	return k
}

func sortedByOrder(m map[uint64]int) []uint64 {
	ids := make([]uint64, 0, len(m))
	for cid := range m {
		ids = append(ids, cid)
	}
	sort.Slice(ids, func(i, j int) bool {
		if m[ids[i]] != m[ids[j]] {
			return m[ids[i]] < m[ids[j]]
		}
		return ids[i] < ids[j]
	})
	return ids
}

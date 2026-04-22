// Package router implements the cms-router HTTP service that handles
// tenant site routing, access control (blur/full dispatch), and proxying.
package router

import (
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"gorm.io/gorm"
)

// Router is the main HTTP handler for the cms-router service.
type Router struct {
	cfg           Config
	db            *gorm.DB
	tenants       *tenantCache
	manifests     *manifestCache
	backendProxy  *httputil.ReverseProxy
	frontendProxy *httputil.ReverseProxy
	httpClient    *http.Client
	frontendHosts map[string]struct{}
}

// New creates a Router with the given config and DB connection.
func New(cfg Config, db *gorm.DB) *Router {
	r := &Router{
		cfg:        cfg,
		db:         db,
		tenants:    newTenantCache(cfg.Cache.TenantTTL),
		manifests:  newManifestCache(cfg.PublicRoot, cfg.Cache.ManifestTTL),
		httpClient: &http.Client{Timeout: cfg.AccessCheckTimeout},
	}

	// Backend reverse proxy (cms-server)
	backendURL, _ := url.Parse("http://" + cfg.BackendAddr)
	r.backendProxy = httputil.NewSingleHostReverseProxy(backendURL)

	// Frontend reverse proxy (Next.js)
	if cfg.FrontendAddr != "" {
		frontendURL, _ := url.Parse("http://" + cfg.FrontendAddr)
		r.frontendProxy = httputil.NewSingleHostReverseProxy(frontendURL)
	}

	// Build frontend domain lookup set
	r.frontendHosts = make(map[string]struct{}, len(cfg.FrontendDomains))
	for _, d := range cfg.FrontendDomains {
		r.frontendHosts[strings.ToLower(d)] = struct{}{}
	}

	return r
}

// ServeHTTP implements http.Handler — the main request dispatch.
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	host := normalizeHost(req.Host)

	// 1. Frontend management pages (app.263x.com)
	if r.isFrontendDomain(host) {
		r.proxyFrontend(w, req)
		return
	}

	// 2. Resolve Host → tenant
	tenant := r.resolveTenant(host)
	if tenant == nil {
		r.serveNotFound(w, req, "unknown domain: "+host)
		return
	}

	p := cleanPath(req.URL.Path)

	// 3. API requests → proxy to cms-server
	if strings.HasPrefix(p, "/api/") {
		r.proxyBackend(w, req)
		return
	}

	// 4. Load manifest
	m := r.manifests.get(tenant.Slug)
	if m == nil {
		r.serveBuildPending(w, tenant)
		return
	}

	// 5. Static assets (CSS/JS/images) → serve directly from public/
	// Try public/{path} first (canonical); fall back to root {path} for
	// compatibility with older builds that wrote static/ at the output root.
	if m.IsAsset(p) {
		if r.tryServeRootFile(w, req, tenant.Slug, filepath.Join("public", p)) {
			return
		}
		if r.tryServeRootFile(w, req, tenant.Slug, p) {
			return
		}
		r.serve404Page(w, req, tenant.Slug)
		return
	}

	// 6. Page routing via manifest
	entry := m.LookupEntry(p)

	// Non-manifest pages: try serving from output root (list pages, sitemap, etc.)
	if entry == nil {
		// Try direct file in tenant output dir (index.html, category/, tag/, sitemap.xml, etc.)
		if r.tryServeRootFile(w, req, tenant.Slug, p) {
			return
		}
		r.serve404Page(w, req, tenant.Slug)
		return
	}

	if !entry.Protected {
		// 7a. Public page
		r.serveFile(w, req, tenant.Slug, filepath.Join("public", p))
		return
	}

	// 7b. Protected page → access decision
	if r.checkAccess(req, accessCheckParams{
		TenantID:          tenant.ID,
		ContentID:         entry.ContentID,
		RequiredTierLevel: entry.RequiredTierLevel,
		HasPaidOnceBlocks: entry.HasPaidOnceBlocks,
	}) {
		r.serveFile(w, req, tenant.Slug, filepath.Join("protected", "full", p))
	} else {
		r.serveFile(w, req, tenant.Slug, filepath.Join("protected", "blur", p))
	}
}

// ---------------------------------------------------------------------------
// Proxying
// ---------------------------------------------------------------------------

func (r *Router) isFrontendDomain(host string) bool {
	_, ok := r.frontendHosts[host]
	return ok
}

func (r *Router) proxyFrontend(w http.ResponseWriter, req *http.Request) {
	if r.frontendProxy == nil {
		http.Error(w, "frontend not configured", http.StatusBadGateway)
		return
	}
	r.frontendProxy.ServeHTTP(w, req)
}

func (r *Router) proxyBackend(w http.ResponseWriter, req *http.Request) {
	r.backendProxy.ServeHTTP(w, req)
}

// ---------------------------------------------------------------------------
// File serving
// ---------------------------------------------------------------------------

// serveFile serves a file from the tenant's build output directory.
// relPath is relative to the tenant's output root (e.g. "public/posts/hello/index.html").
func (r *Router) serveFile(w http.ResponseWriter, req *http.Request, slug, relPath string) {
	absPath := filepath.Join(r.cfg.PublicRoot, "@"+slug, relPath)

	// Normalise: if relPath doesn't end with a filename, try index.html
	if !hasFileExtension(relPath) {
		candidate := filepath.Join(absPath, "index.html")
		if _, err := os.Stat(candidate); err == nil {
			absPath = candidate
		}
	}

	http.ServeFile(w, req, absPath)
}

// tryServeRootFile attempts to serve files that live at the tenant's output root
// (not under public/ or protected/) — e.g. index.html, sitemap.xml, feed.xml,
// category/*/index.html, tag/*/index.html, page/*/index.html.
func (r *Router) tryServeRootFile(w http.ResponseWriter, req *http.Request, slug, reqPath string) bool {
	absPath := filepath.Join(r.cfg.PublicRoot, "@"+slug, reqPath)

	// Try exact path
	if info, err := os.Stat(absPath); err == nil && !info.IsDir() {
		http.ServeFile(w, req, absPath)
		return true
	}

	// Try path/index.html
	candidate := filepath.Join(absPath, "index.html")
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		http.ServeFile(w, req, candidate)
		return true
	}

	return false
}

// ---------------------------------------------------------------------------
// Error pages
// ---------------------------------------------------------------------------

func (r *Router) serveNotFound(w http.ResponseWriter, req *http.Request, reason string) {
	log.Printf("[router] 404: %s %s (%s)", req.Method, req.URL.Path, reason)
	http.Error(w, "Not Found", http.StatusNotFound)
}

func (r *Router) serve404Page(w http.ResponseWriter, req *http.Request, slug string) {
	// Try tenant's custom 404 page
	custom404 := filepath.Join(r.cfg.PublicRoot, "@"+slug, "404.html")
	if _, err := os.Stat(custom404); err == nil {
		w.WriteHeader(http.StatusNotFound)
		data, _ := os.ReadFile(custom404)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(data)
		return
	}
	// Fallback: try public/404.html
	custom404pub := filepath.Join(r.cfg.PublicRoot, "@"+slug, "public", "404.html")
	if _, err := os.Stat(custom404pub); err == nil {
		w.WriteHeader(http.StatusNotFound)
		data, _ := os.ReadFile(custom404pub)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(data)
		return
	}
	http.Error(w, "Not Found", http.StatusNotFound)
}

func (r *Router) serveBuildPending(w http.ResponseWriter, tenant *TenantInfo) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	fmt.Fprintf(w, `<!doctype html>
<html><head><meta charset="utf-8"><title>%s</title>
<style>body{display:flex;justify-content:center;align-items:center;min-height:100vh;margin:0;font-family:system-ui;background:#f5f5f5;color:#333}
.box{text-align:center;padding:2rem}h1{font-size:1.5rem}p{color:#666}</style></head>
<body><div class="box"><h1>🚧 站点正在建设中</h1><p>%s 的站点尚未发布，请稍后再试。</p></div></body></html>`,
		tenant.Slug, tenant.Slug)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// cleanPath normalises a URL path: ensures leading slash, cleans ".." etc.
func cleanPath(p string) string {
	if p == "" {
		p = "/"
	}
	return path.Clean(p)
}

// hasFileExtension returns true if the path ends with a file extension.
func hasFileExtension(p string) bool {
	ext := filepath.Ext(filepath.Base(p))
	return ext != ""
}

// Ensure Router implements http.Handler.
var _ http.Handler = (*Router)(nil)


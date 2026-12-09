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
	accessRules   *accessRulesCache
	backendProxy  *httputil.ReverseProxy
	frontendProxy *httputil.ReverseProxy
	httpClient    *http.Client
	frontendHosts map[string]struct{}
}

// New creates a Router with the given config and DB connection.
func New(cfg Config, db *gorm.DB) *Router {
	r := &Router{
		cfg:         cfg,
		db:          db,
		tenants:     newTenantCache(cfg.Cache.TenantTTL),
		manifests:   newManifestCache(cfg.PublicRoot, cfg.Cache.ManifestTTL),
		accessRules: newAccessRulesCache(cfg.PublicRoot, cfg.Cache.ManifestTTL),
		httpClient:  &http.Client{Timeout: cfg.AccessCheckTimeout},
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

	// 2a. Suspended / blocked tenants — serve a friendly unavailable page
	// instead of routing normally (which would either show stale content or 404).
	if !tenant.IsServable() {
		r.serveTenantUnavailable(w, tenant)
		return
	}

	p := cleanPath(req.URL.Path)

	// 3. API requests → proxy to cms-server
	if strings.HasPrefix(p, "/api/") {
		r.proxyBackend(w, req)
		return
	}

	// Block direct requests to internal filesystem paths.
	// protected/full/* and protected/blur/* are filesystem paths used internally;
	// the router maps clean URLs like /posts/hello/ → those files after checkAccess.
	// Direct URL access to /protected/ must return 404 — the router is the sole
	// arbiter of which version (full vs blur) any visitor receives.
	if strings.HasPrefix(p, "/protected/") {
		http.NotFound(w, req)
		return
	}

	// Cross-domain auth relay: the platform can link to a creator site with
	// ?_token=JWT appended. The router reads it, sets a domain-scoped cookie
	// (so subsequent requests carry the token without query params), then
	// redirects to the clean URL. checkAccess runs normally after the redirect.
	//
	// This lets already-logged-in platform visitors access creator sites on
	// subdomains or custom domains without having to log in again.
	if tk := req.URL.Query().Get("_token"); tk != "" {
		r.handleTokenRelay(w, req, tk)
		return
	}

	// 3a. Auth pages — served by the router so visitors can log in/register
	// directly on any tenant domain (subdomain or custom domain) without
	// being redirected to the platform.
	// The platform domain's /login and /register are handled by Next.js (step 1).
	switch p {
	case "/login", "/_cms/login":
		r.serveLoginPage(w, req, tenant)
		return
	case "/register", "/_cms/register":
		r.serveRegisterPage(w, req, tenant)
		return
	case "/subscribe", "/_cms/subscribe":
		r.serveSubscribePage(w, req, tenant)
		return
	case "/_cms/recharge":
		r.serveRechargePage(w, req, tenant)
		return
	case "/_cms/purchase":
		r.servePurchasePage(w, req, tenant)
		return
	case "/_cms/account":
		r.serveAccountPage(w, req, tenant)
		return
	case "/_cms/account/subscriptions":
		r.serveAccountSubscriptionsPage(w, req, tenant)
		return
	case "/_cms/account/purchases":
		r.serveAccountPurchasesPage(w, req, tenant)
		return
	case "/_cms/logout":
		r.handleLogout(w, req)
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

	// Non-manifest pages: try serving from public/ (list pages, sitemap, etc.)
	if entry == nil {
		// Hugo output lives under public/ — try public/{path} first, then root {path}
		// for backward compatibility with older builds.
		if r.tryServeRootFile(w, req, tenant.Slug, filepath.Join("public", p)) {
			return
		}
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
	applyProtectedPageCacheHeaders(w.Header())
	rule := r.accessRules.getRule(tenant.Slug, p)
	if r.checkAccess(req, accessCheckParams{
		TenantID:  tenant.ID,
		RoutePath: p,
		RuleID:    accessRuleID(rule),
	}) {
		// Subscriber / authorised → full content; fall back to public if missing.
		if !r.tryServeRootFile(w, req, tenant.Slug, filepath.Join("protected", "full", p)) {
			r.serveFile(w, req, tenant.Slug, filepath.Join("public", p))
		}
	} else {
		// Not authorised → blur version; fall back to login redirect if missing.
		if !r.tryServeRootFile(w, req, tenant.Slug, filepath.Join("protected", "blur", p)) {
			if !r.tryServeRootFile(w, req, tenant.Slug, filepath.Join("public", p)) {
				http.Redirect(w, req, "/_cms/login?return_to="+req.URL.Path, http.StatusFound)
			}
		}
	}
}

func applyProtectedPageCacheHeaders(h http.Header) {
	if h == nil {
		return
	}
	h.Set("Cache-Control", "private, no-store, max-age=0")
	h.Set("Pragma", "no-cache")
	appendVaryHeader(h, "Cookie")
	appendVaryHeader(h, "Authorization")
}

func appendVaryHeader(h http.Header, value string) {
	value = strings.TrimSpace(value)
	if h == nil || value == "" {
		return
	}
	existing := h.Values("Vary")
	for _, headerValue := range existing {
		for _, item := range strings.Split(headerValue, ",") {
			if strings.EqualFold(strings.TrimSpace(item), value) {
				return
			}
		}
	}
	h.Add("Vary", value)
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
	absPath, ok := r.tenantAbsPath(slug, relPath)
	if !ok {
		r.serve404Page(w, req, slug)
		return
	}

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
	absPath, ok := r.tenantAbsPath(slug, reqPath)
	if !ok {
		return false
	}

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
	// 1. Theme-rendered 404 at output root (GoEngine writes it here).
	if r.tryServeStatus(w, http.StatusNotFound, filepath.Join(r.cfg.PublicRoot, "@"+slug, "404.html")) {
		return
	}
	// 2. Hugo output under public/ (framework build writes here).
	if r.tryServeStatus(w, http.StatusNotFound, filepath.Join(r.cfg.PublicRoot, "@"+slug, "public", "404.html")) {
		return
	}
	// 3. Built-in fallback — friendly HTML, never a bare text response.
	r.serveBuiltin404(w, slug)
}

// tryServeStatus serves path with the given HTTP status code when the file
// exists. Returns true on success so the caller can early-return.
func (r *Router) tryServeStatus(w http.ResponseWriter, status int, path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(data)
	return true
}

// serveBuiltin404 renders a minimal but friendly 404 page when the tenant has
// no theme-generated 404.html (e.g. brand-new site, never built).
func (r *Router) serveBuiltin404(w http.ResponseWriter, slug string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	fmt.Fprintf(w, `<!doctype html>
<html><head><meta charset="utf-8"><title>页面不存在 · %s</title>
<style>
*{box-sizing:border-box;margin:0;padding:0}
body{display:flex;justify-content:center;align-items:center;min-height:100vh;
     font-family:system-ui,-apple-system,sans-serif;background:#f9fafb;color:#111}
.card{text-align:center;padding:3rem 2rem;max-width:420px}
.code{font-size:4rem;font-weight:700;color:#e5e7eb;line-height:1;margin-bottom:1rem}
h1{font-size:1.25rem;font-weight:600;margin-bottom:.75rem}
p{color:#6b7280;line-height:1.6;font-size:.9rem;margin-bottom:1.5rem}
a{color:#4f46e5;text-decoration:none}a:hover{text-decoration:underline}
</style></head>
<body><div class="card">
  <div class="code">404</div>
  <h1>页面不存在</h1>
  <p>您访问的页面不存在或已被移除。</p>
  <a href="/">← 返回首页</a>
</div></body></html>`, slug)
}

func (r *Router) serveBuildPending(w http.ResponseWriter, tenant *TenantInfo) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	fmt.Fprintf(w, `<!doctype html>
<html><head><meta charset="utf-8"><title>即将上线 · %s</title>
<style>
*{box-sizing:border-box;margin:0;padding:0}
body{display:flex;justify-content:center;align-items:center;min-height:100vh;
     font-family:system-ui,-apple-system,sans-serif;background:#f9fafb;color:#111}
.card{text-align:center;padding:3rem 2rem;max-width:420px}
.icon{font-size:3rem;margin-bottom:1.25rem}
h1{font-size:1.5rem;font-weight:600;margin-bottom:.75rem}
p{color:#6b7280;line-height:1.6;font-size:.95rem}
</style></head>
<body><div class="card">
  <div class="icon">✨</div>
  <h1>即将上线</h1>
  <p>这里是 <strong>%s</strong> 的站点，内容正在准备中，敬请期待。</p>
</div></body></html>`,
		tenant.Slug, tenant.Slug)
}

// serveTenantUnavailable renders a friendly "site unavailable" page for
// suspended or blocked tenants. It returns HTTP 451 (Unavailable For Legal
// Reasons) for blocked accounts and 503 for temporarily suspended ones so
// search-engine crawlers handle them correctly.
func (r *Router) serveTenantUnavailable(w http.ResponseWriter, tenant *TenantInfo) {
	statusCode := http.StatusServiceUnavailable // 503 — suspended
	icon := "🔒"
	heading := "站点已暂停"
	body := "该站点目前暂时无法访问，请稍后再试。"

	if tenant.Status == "blocked" {
		statusCode = http.StatusUnavailableForLegalReasons // 451
		icon = "🚫"
		heading = "站点已停止服务"
		body = "根据平台规定，该站点已被停止服务。"
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(statusCode)
	fmt.Fprintf(w, `<!doctype html>
<html><head><meta charset="utf-8"><title>%s · %s</title>
<style>
*{box-sizing:border-box;margin:0;padding:0}
body{display:flex;justify-content:center;align-items:center;min-height:100vh;
     font-family:system-ui,-apple-system,sans-serif;background:#f9fafb;color:#111}
.card{text-align:center;padding:3rem 2rem;max-width:420px}
.icon{font-size:3rem;margin-bottom:1.25rem}
h1{font-size:1.5rem;font-weight:600;margin-bottom:.75rem}
p{color:#6b7280;line-height:1.6;font-size:.95rem}
</style></head>
<body><div class="card">
  <div class="icon">%s</div>
  <h1>%s</h1>
  <p>%s</p>
</div></body></html>`,
		heading, tenant.Slug,
		icon, heading, body)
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

// tenantAbsPath resolves relPath under the tenant's output root and rejects any
// path that escapes it (defence against encoded ".." / traversal in URLs).
func (r *Router) tenantAbsPath(slug, relPath string) (string, bool) {
	root := filepath.Join(r.cfg.PublicRoot, "@"+slug)
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", false
	}
	absTarget, err := filepath.Abs(filepath.Join(root, relPath))
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return "", false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return absTarget, true
}

// hasFileExtension returns true if the path ends with a file extension.
func hasFileExtension(p string) bool {
	ext := filepath.Ext(filepath.Base(p))
	return ext != ""
}

// Ensure Router implements http.Handler.
var _ http.Handler = (*Router)(nil)

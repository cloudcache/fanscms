package caddy

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func newTestManager(t *testing.T) (*Manager, *fakeAdmin) {
	t.Helper()
	fa := &fakeAdmin{}

	mgr := NewManager(Config{
		AdminAPI:     "http://caddy.local",
		BackendAddr:  "localhost:8080",
		FrontendAddr: "localhost:3000",
		PublicRoot:   "/var/www/public",
		Enabled:      true,
	})
	mgr.client = &http.Client{Transport: fa}
	return mgr, fa
}

type fakeAdmin struct {
	mu       sync.Mutex
	calls    int
	lastBody []byte
	status   int
}

func (f *fakeAdmin) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++

	body, _ := io.ReadAll(r.Body)
	f.lastBody = body
	status := f.status
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
		Header:     make(http.Header),
	}, nil
}

func (f *fakeAdmin) getCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (f *fakeAdmin) setStatus(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = status
}

func (f *fakeAdmin) getLastConfig(t *testing.T) caddyConfig {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	var cfg caddyConfig
	if err := json.Unmarshal(f.lastBody, &cfg); err != nil {
		t.Fatalf("unmarshal caddy config: %v", err)
	}
	return cfg
}

func TestDisabledManagerIsNoop(t *testing.T) {
	mgr := NewManager(Config{Enabled: false})

	if err := mgr.AddDomain("example.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if err := mgr.RemoveDomain("example.com"); err != nil {
		t.Fatalf("RemoveDomain: %v", err)
	}
	domains, err := mgr.ListDomains()
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	if domains != nil {
		t.Fatalf("expected nil domains, got %v", domains)
	}
	if err := mgr.SyncDomains([]DomainBinding{{Domain: "a.com", TenantSlug: "a"}}); err != nil {
		t.Fatalf("SyncDomains: %v", err)
	}
}

func TestAddDomainBinding_StaticRoute(t *testing.T) {
	mgr, fa := newTestManager(t)

	if err := mgr.AddDomainBinding("blog.example.com", "platform"); err != nil {
		t.Fatalf("AddDomainBinding: %v", err)
	}

	if fa.getCalls() != 1 {
		t.Fatalf("expected 1 /load call, got %d", fa.getCalls())
	}

	cfg := fa.getLastConfig(t)
	routes := cfg.Apps.HTTP.Servers["srv0"].Routes
	if len(routes) != 1 {
		t.Fatalf("expected 1 route, got %d", len(routes))
	}
	route := routes[0]
	if route.Match[0].Host[0] != "blog.example.com" {
		t.Fatalf("unexpected host: %s", route.Match[0].Host[0])
	}

	subroute := route.Handle[0]
	if subroute.Handler != "subroute" {
		t.Fatalf("expected subroute handler, got %s", subroute.Handler)
	}
	if len(subroute.Routes) != 2 {
		t.Fatalf("expected 2 subroutes, got %d", len(subroute.Routes))
	}

	apiRoute := subroute.Routes[0]
	if apiRoute.Match[0].Path[0] != "/api/*" {
		t.Fatalf("expected /api/*, got %v", apiRoute.Match)
	}
	if apiRoute.Handle[0].Upstreams[0].Dial != "localhost:8080" {
		t.Fatalf("unexpected backend dial: %s", apiRoute.Handle[0].Upstreams[0].Dial)
	}

	staticRoute := subroute.Routes[1]
	if staticRoute.Handle[0].Handler != "file_server" {
		t.Fatalf("expected file_server, got %s", staticRoute.Handle[0].Handler)
	}
	if staticRoute.Handle[0].Root != "/var/www/public/@platform/public" {
		t.Fatalf("unexpected static root: %s", staticRoute.Handle[0].Root)
	}
}

func TestAddDomainLegacyFallbackToFrontend(t *testing.T) {
	mgr, fa := newTestManager(t)

	if err := mgr.AddDomain("legacy.example.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}

	cfg := fa.getLastConfig(t)
	subroute := cfg.Apps.HTTP.Servers["srv0"].Routes[0].Handle[0]
	fallback := subroute.Routes[1]
	if fallback.Handle[0].Handler != "reverse_proxy" {
		t.Fatalf("expected reverse_proxy fallback, got %s", fallback.Handle[0].Handler)
	}
	if fallback.Handle[0].Upstreams[0].Dial != "localhost:3000" {
		t.Fatalf("unexpected frontend dial: %s", fallback.Handle[0].Upstreams[0].Dial)
	}
}

func TestSyncDomains(t *testing.T) {
	mgr, fa := newTestManager(t)

	_ = mgr.AddDomainBinding("old.com", "old")
	if err := mgr.SyncDomains([]DomainBinding{
		{Domain: "new1.com", TenantSlug: "alice"},
		{Domain: "new2.com", TenantSlug: "bob"},
	}); err != nil {
		t.Fatalf("SyncDomains: %v", err)
	}

	cfg := fa.getLastConfig(t)
	routes := cfg.Apps.HTTP.Servers["srv0"].Routes
	if len(routes) != 2 {
		t.Fatalf("expected 2 routes after sync, got %d", len(routes))
	}
}

func TestStaticBindingsMergedWithDynamicSync(t *testing.T) {
	mgr, fa := newTestManager(t)
	mgr.cfg.StaticBindings = []DomainBinding{
		{Domain: "app.example.com", TenantSlug: ""},
		{Domain: "www.example.com", TenantSlug: "platform"},
	}

	if err := mgr.SyncDomains([]DomainBinding{
		{Domain: "writer.example.com", TenantSlug: "writer"},
	}); err != nil {
		t.Fatalf("SyncDomains: %v", err)
	}

	cfg := fa.getLastConfig(t)
	routes := cfg.Apps.HTTP.Servers["srv0"].Routes
	if len(routes) != 3 {
		t.Fatalf("expected 3 routes (2 static + 1 dynamic), got %d", len(routes))
	}

	hosts := make(map[string]bool, len(routes))
	for _, route := range routes {
		if len(route.Match) == 0 || len(route.Match[0].Host) == 0 {
			continue
		}
		hosts[route.Match[0].Host[0]] = true
	}
	for _, expected := range []string{"app.example.com", "www.example.com", "writer.example.com"} {
		if !hosts[expected] {
			t.Fatalf("missing host route %s", expected)
		}
	}
}

func TestSyncDomains_ConflictWithStaticBinding(t *testing.T) {
	mgr, _ := newTestManager(t)
	mgr.cfg.StaticBindings = []DomainBinding{
		{Domain: "app.example.com", TenantSlug: ""},
	}

	err := mgr.SyncDomains([]DomainBinding{
		{Domain: "app.example.com", TenantSlug: "platform"},
	})
	if err == nil {
		t.Fatalf("expected conflict error, got nil")
	}
	if !strings.Contains(err.Error(), "domain binding conflict") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAddDomainBinding_RollbackOnReloadError(t *testing.T) {
	mgr, fa := newTestManager(t)

	if err := mgr.AddDomainBinding("ok.example.com", "ok"); err != nil {
		t.Fatalf("AddDomainBinding ok: %v", err)
	}

	fa.setStatus(http.StatusBadRequest)
	err := mgr.AddDomainBinding("bad.example.com", "bad")
	if err == nil {
		t.Fatalf("expected error when caddy load fails")
	}

	domains, listErr := mgr.ListDomains()
	if listErr != nil {
		t.Fatalf("ListDomains: %v", listErr)
	}
	if len(domains) != 1 || domains[0] != "ok.example.com" {
		t.Fatalf("expected rollback to keep only ok.example.com, got %v", domains)
	}
}

func TestRemoveDomain_RollbackOnReloadError(t *testing.T) {
	mgr, fa := newTestManager(t)

	if err := mgr.AddDomainBinding("keep.example.com", "keep"); err != nil {
		t.Fatalf("AddDomainBinding keep: %v", err)
	}
	if err := mgr.AddDomainBinding("drop.example.com", "drop"); err != nil {
		t.Fatalf("AddDomainBinding drop: %v", err)
	}

	fa.setStatus(http.StatusBadRequest)
	err := mgr.RemoveDomain("drop.example.com")
	if err == nil {
		t.Fatalf("expected error when caddy load fails")
	}

	domains, listErr := mgr.ListDomains()
	if listErr != nil {
		t.Fatalf("ListDomains: %v", listErr)
	}
	if len(domains) != 2 {
		t.Fatalf("expected rollback to keep both domains, got %v", domains)
	}
}

func TestTLSAutomationIncludesSubjects(t *testing.T) {
	mgr, fa := newTestManager(t)
	_ = mgr.AddDomainBinding("secure.example.com", "secure")

	cfg := fa.getLastConfig(t)
	if cfg.Apps.TLS == nil {
		t.Fatal("expected TLS config")
	}
	policies := cfg.Apps.TLS.Automation.Policies
	if len(policies) == 0 {
		t.Fatalf("expected policies, got 0")
	}
	if policies[0].Subjects[0] != "secure.example.com" {
		t.Fatalf("unexpected TLS subject: %s", policies[0].Subjects[0])
	}
}

func TestOnDemandTLSConfig(t *testing.T) {
	mgr, fa := newTestManager(t)
	mgr.cfg.OnDemandEnabled = true
	mgr.cfg.OnDemandAskURL = "http://localhost:8080/api/v1/internal/caddy/on-demand-check?token=abc"

	if err := mgr.AddDomainBinding("od.example.com", "od"); err != nil {
		t.Fatalf("AddDomainBinding: %v", err)
	}

	cfg := fa.getLastConfig(t)
	if cfg.Apps.TLS == nil || cfg.Apps.TLS.Automation == nil {
		t.Fatalf("expected tls automation")
	}
	if cfg.Apps.TLS.Automation.OnDemand == nil {
		t.Fatalf("expected on-demand config")
	}
	if cfg.Apps.TLS.Automation.OnDemand.Ask == "" {
		t.Fatalf("expected ask url")
	}
	if cfg.Apps.TLS.Automation.OnDemand.RateLimit != nil {
		t.Fatalf("expected no on-demand rate limit for compatibility mode")
	}
}

func TestCaddyAPIError(t *testing.T) {
	mgr := NewManager(Config{
		AdminAPI: "http://caddy.local",
		Enabled:  true,
	})
	mgr.client = &http.Client{
		Transport: &fakeAdmin{status: http.StatusBadRequest},
	}

	err := mgr.AddDomainBinding("fail.com", "fail")
	if err == nil {
		t.Fatal("expected error from Caddy API")
	}
}

func TestDefaultConfig(t *testing.T) {
	mgr := NewManager(Config{})
	if mgr.cfg.AdminAPI != "http://localhost:2019" {
		t.Fatalf("unexpected default AdminAPI: %s", mgr.cfg.AdminAPI)
	}
	if mgr.cfg.BackendAddr != "localhost:8080" {
		t.Fatalf("unexpected default BackendAddr: %s", mgr.cfg.BackendAddr)
	}
	if mgr.cfg.FrontendAddr != "localhost:3000" {
		t.Fatalf("unexpected default FrontendAddr: %s", mgr.cfg.FrontendAddr)
	}
	if mgr.cfg.PublicRoot != "./public" {
		t.Fatalf("unexpected default PublicRoot: %s", mgr.cfg.PublicRoot)
	}
}

func TestNormalizeDomain_RejectsWildcard(t *testing.T) {
	if got := normalizeDomain("*.example.com"); got != "" {
		t.Fatalf("expected wildcard domain to be rejected, got %q", got)
	}
	if got := normalizeDomain("https://*.example.com/path"); got != "" {
		t.Fatalf("expected wildcard domain to be rejected, got %q", got)
	}
}

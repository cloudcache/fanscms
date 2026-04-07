package caddy

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// newTestManager creates a Manager backed by a fake Caddy admin API.
// The handler records each /load request body so tests can inspect it.
func newTestManager(t *testing.T) (*Manager, *fakeAdmin) {
	t.Helper()
	fa := &fakeAdmin{}
	srv := httptest.NewServer(fa)
	t.Cleanup(srv.Close)

	mgr := NewManager(Config{
		AdminAPI:     srv.URL,
		BackendAddr:  "localhost:8080",
		FrontendAddr: "localhost:3000",
		Enabled:      true,
	})
	return mgr, fa
}

type fakeAdmin struct {
	mu       sync.Mutex
	calls    int
	lastBody []byte
}

func (f *fakeAdmin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++

	body, _ := io.ReadAll(r.Body)
	f.lastBody = body
	w.WriteHeader(http.StatusOK)
}

func (f *fakeAdmin) getCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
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
	if err := mgr.SyncDomains([]string{"a.com"}); err != nil {
		t.Fatalf("SyncDomains: %v", err)
	}
}

func TestAddDomain(t *testing.T) {
	mgr, fa := newTestManager(t)

	if err := mgr.AddDomain("blog.example.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}

	if fa.getCalls() != 1 {
		t.Fatalf("expected 1 /load call, got %d", fa.getCalls())
	}

	cfg := fa.getLastConfig(t)
	routes := cfg.Apps.HTTP.Servers["srv0"].Routes
	if len(routes) != 1 {
		t.Fatalf("expected 1 route, got %d", len(routes))
	}
	if routes[0].Match[0].Host[0] != "blog.example.com" {
		t.Fatalf("unexpected host: %s", routes[0].Match[0].Host[0])
	}
	if !routes[0].Terminal {
		t.Fatal("route should be terminal")
	}

	// Subroute should have 2 inner routes: /api/* and catch-all.
	subroute := routes[0].Handle[0]
	if subroute.Handler != "subroute" {
		t.Fatalf("expected subroute handler, got %s", subroute.Handler)
	}
	if len(subroute.Routes) != 2 {
		t.Fatalf("expected 2 subroute entries, got %d", len(subroute.Routes))
	}

	// First inner route: /api/* -> backend.
	apiRoute := subroute.Routes[0]
	if apiRoute.Match[0].Path[0] != "/api/*" {
		t.Fatalf("expected /api/* path, got %s", apiRoute.Match[0].Path[0])
	}
	if apiRoute.Handle[0].Upstreams[0].Dial != "localhost:8080" {
		t.Fatalf("unexpected backend dial: %s", apiRoute.Handle[0].Upstreams[0].Dial)
	}

	// Second inner route: catch-all -> frontend.
	frontRoute := subroute.Routes[1]
	if frontRoute.Handle[0].Upstreams[0].Dial != "localhost:3000" {
		t.Fatalf("unexpected frontend dial: %s", frontRoute.Handle[0].Upstreams[0].Dial)
	}
}

func TestAddDomainIdempotent(t *testing.T) {
	mgr, fa := newTestManager(t)

	_ = mgr.AddDomain("a.com")
	_ = mgr.AddDomain("a.com") // duplicate

	if fa.getCalls() != 2 {
		t.Fatalf("expected 2 /load calls, got %d", fa.getCalls())
	}

	cfg := fa.getLastConfig(t)
	routes := cfg.Apps.HTTP.Servers["srv0"].Routes
	if len(routes) != 1 {
		t.Fatalf("expected 1 route after duplicate add, got %d", len(routes))
	}
}

func TestRemoveDomain(t *testing.T) {
	mgr, fa := newTestManager(t)

	_ = mgr.AddDomain("a.com")
	_ = mgr.AddDomain("b.com")
	if err := mgr.RemoveDomain("a.com"); err != nil {
		t.Fatalf("RemoveDomain: %v", err)
	}

	cfg := fa.getLastConfig(t)
	routes := cfg.Apps.HTTP.Servers["srv0"].Routes
	if len(routes) != 1 {
		t.Fatalf("expected 1 route after remove, got %d", len(routes))
	}
	if routes[0].Match[0].Host[0] != "b.com" {
		t.Fatalf("wrong remaining domain: %s", routes[0].Match[0].Host[0])
	}
}

func TestListDomains(t *testing.T) {
	mgr, _ := newTestManager(t)

	_ = mgr.AddDomain("x.com")
	_ = mgr.AddDomain("y.com")

	domains, err := mgr.ListDomains()
	if err != nil {
		t.Fatalf("ListDomains: %v", err)
	}
	if len(domains) != 2 {
		t.Fatalf("expected 2 domains, got %d", len(domains))
	}

	got := map[string]bool{}
	for _, d := range domains {
		got[d] = true
	}
	if !got["x.com"] || !got["y.com"] {
		t.Fatalf("missing domains: %v", domains)
	}
}

func TestSyncDomains(t *testing.T) {
	mgr, fa := newTestManager(t)

	_ = mgr.AddDomain("old.com")
	if err := mgr.SyncDomains([]string{"new1.com", "new2.com"}); err != nil {
		t.Fatalf("SyncDomains: %v", err)
	}

	cfg := fa.getLastConfig(t)
	routes := cfg.Apps.HTTP.Servers["srv0"].Routes
	if len(routes) != 2 {
		t.Fatalf("expected 2 routes after sync, got %d", len(routes))
	}

	hosts := map[string]bool{}
	for _, r := range routes {
		hosts[r.Match[0].Host[0]] = true
	}
	if hosts["old.com"] {
		t.Fatal("old.com should have been removed by sync")
	}
	if !hosts["new1.com"] || !hosts["new2.com"] {
		t.Fatalf("missing synced domains: %v", hosts)
	}
}

func TestTLSAutomation(t *testing.T) {
	mgr, fa := newTestManager(t)

	_ = mgr.AddDomain("secure.example.com")

	cfg := fa.getLastConfig(t)
	if cfg.Apps.TLS == nil {
		t.Fatal("expected TLS config")
	}
	policies := cfg.Apps.TLS.Automation.Policies
	if len(policies) != 1 {
		t.Fatalf("expected 1 TLS policy, got %d", len(policies))
	}
	if policies[0].Subjects[0] != "secure.example.com" {
		t.Fatalf("unexpected TLS subject: %s", policies[0].Subjects[0])
	}
	if policies[0].Issuers[0].Module != "acme" {
		t.Fatalf("expected acme issuer, got %s", policies[0].Issuers[0].Module)
	}
}

func TestCaddyAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad config"}`))
	}))
	defer srv.Close()

	mgr := NewManager(Config{
		AdminAPI: srv.URL,
		Enabled:  true,
	})

	err := mgr.AddDomain("fail.com")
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
}

package caddy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Config holds Caddy integration settings.
type Config struct {
	AdminAPI            string          `yaml:"admin_api"`              // Caddy admin API URL, default "http://localhost:2019"
	BackendAddr         string          `yaml:"backend_addr"`           // Backend upstream, default "localhost:8080"
	FrontendAddr        string          `yaml:"frontend_addr"`          // Legacy fallback upstream when tenant slug is missing
	PublicRoot          string          `yaml:"public_root"`            // Static root base, default "./public"
	StaticBindings      []DomainBinding `yaml:"static_bindings"`        // Static host bindings managed by cms-server
	PlatformDomain      string          `yaml:"-"`                      // Platform base domain, e.g. "example.com"
	Enabled             bool            `yaml:"enabled"`                // If false, all operations are no-ops
	OnDemandEnabled     bool            `yaml:"on_demand_enabled"`      // Enable on-demand TLS policy
	OnDemandAskURL      string          `yaml:"on_demand_ask_url"`      // Ask endpoint URL
	OnDemandAskToken    string          `yaml:"on_demand_ask_token"`    // Shared token for ask endpoint
	OnDemandRateLimit   int             `yaml:"on_demand_rate_limit"`   // Ask burst per minute
	OnDemandAllowedIPs  []string        `yaml:"on_demand_allowed_ips"`  // Optional source IP allowlist for ask endpoint
	OnDemandAllowSuffix []string        `yaml:"on_demand_allow_suffix"` // Optional suffix allowlist for ask endpoint
}

// DomainBinding binds a host to a tenant static output root.
type DomainBinding struct {
	Domain     string
	TenantSlug string
}

// Manager handles dynamic Caddy configuration via its admin API.
type Manager struct {
	cfg      Config
	mu       sync.Mutex
	bindings map[string]DomainBinding
	client   *http.Client
}

// NewManager creates a new Caddy Manager with the given config.
func NewManager(cfg Config) *Manager {
	if cfg.AdminAPI == "" {
		cfg.AdminAPI = "http://localhost:2019"
	}
	if cfg.BackendAddr == "" {
		cfg.BackendAddr = "localhost:8080"
	}
	if cfg.FrontendAddr == "" {
		cfg.FrontendAddr = "localhost:3000"
	}
	if cfg.PublicRoot == "" {
		cfg.PublicRoot = "./public"
	}
	return &Manager{
		cfg:      cfg,
		bindings: make(map[string]DomainBinding),
		client:   &http.Client{},
	}
}

// AddDomain keeps backward compatibility with legacy call sites.
// If tenant slug is unknown, it falls back to frontend proxy route.
func (m *Manager) AddDomain(domain string) error {
	return m.AddDomainBinding(domain, "")
}

// AddDomainBinding registers/updates a domain binding.
func (m *Manager) AddDomainBinding(domain, tenantSlug string) error {
	if !m.cfg.Enabled {
		return nil
	}
	domain = normalizeDomain(domain)
	if domain == "" {
		return fmt.Errorf("empty domain")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	next := cloneBindings(m.bindings)
	next[domain] = DomainBinding{
		Domain:     domain,
		TenantSlug: strings.TrimSpace(tenantSlug),
	}
	if err := m.reloadWithBindings(next); err != nil {
		return err
	}
	m.bindings = next
	return nil
}

// RemoveDomain removes a custom domain from Caddy.
func (m *Manager) RemoveDomain(domain string) error {
	if !m.cfg.Enabled {
		return nil
	}
	domain = normalizeDomain(domain)
	if domain == "" {
		return nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	next := cloneBindings(m.bindings)
	delete(next, domain)
	if err := m.reloadWithBindings(next); err != nil {
		return err
	}
	m.bindings = next
	return nil
}

// ListDomains returns all currently configured custom domains.
func (m *Manager) ListDomains() ([]string, error) {
	if !m.cfg.Enabled {
		return nil, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]string, 0, len(m.bindings))
	for domain := range m.bindings {
		out = append(out, domain)
	}
	sort.Strings(out)
	return out, nil
}

// SyncDomains reconciles the in-memory bindings with the provided list.
func (m *Manager) SyncDomains(bindings []DomainBinding) error {
	if !m.cfg.Enabled {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	next := make(map[string]DomainBinding, len(bindings))
	for _, item := range bindings {
		domain := normalizeDomain(item.Domain)
		if domain == "" {
			continue
		}
		next[domain] = DomainBinding{
			Domain:     domain,
			TenantSlug: strings.TrimSpace(item.TenantSlug),
		}
	}
	if err := m.reloadWithBindings(next); err != nil {
		return err
	}
	m.bindings = next
	return nil
}

// reload rebuilds the full Caddy JSON config and POSTs it to /load.
// Must be called with m.mu held.
func (m *Manager) reload() error {
	return m.reloadWithBindings(m.bindings)
}

func (m *Manager) reloadWithBindings(bindings map[string]DomainBinding) error {
	cfg, err := m.buildConfig(bindings)
	if err != nil {
		return err
	}

	body, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("caddy: marshal config: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, m.cfg.AdminAPI+"/load", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("caddy: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("caddy: post /load: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("caddy: /load returned %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}

// ──────────────────────── Caddy JSON config structs ────────────────────────

type caddyConfig struct {
	Apps *caddyApps `json:"apps,omitempty"`
}

type caddyApps struct {
	HTTP *caddyHTTP   `json:"http,omitempty"`
	TLS  *caddyTLSApp `json:"tls,omitempty"`
}

type caddyHTTP struct {
	Servers map[string]*caddyServer `json:"servers,omitempty"`
}

type caddyServer struct {
	Listen []string     `json:"listen,omitempty"`
	Routes []caddyRoute `json:"routes,omitempty"`
}

type caddyRoute struct {
	Match    []caddyMatch   `json:"match,omitempty"`
	Handle   []caddyHandler `json:"handle,omitempty"`
	Terminal bool           `json:"terminal,omitempty"`
}

type caddyMatch struct {
	Host []string `json:"host,omitempty"`
	Path []string `json:"path,omitempty"`
}

type caddyHandler struct {
	Handler   string          `json:"handler"`
	Routes    []caddyRoute    `json:"routes,omitempty"`
	Upstreams []caddyUpstream `json:"upstreams,omitempty"`
	Root      string          `json:"root,omitempty"`
}

type caddyUpstream struct {
	Dial string `json:"dial"`
}

type caddyTLSApp struct {
	Automation *caddyTLSAutomation `json:"automation,omitempty"`
}

type caddyTLSAutomation struct {
	Policies []caddyTLSPolicy  `json:"policies,omitempty"`
	OnDemand *caddyTLSOnDemand `json:"on_demand,omitempty"`
}

type caddyTLSOnDemand struct {
	Ask       string             `json:"ask,omitempty"`
	RateLimit *caddyTLSRateLimit `json:"rate_limit,omitempty"`
}

type caddyTLSRateLimit struct {
	Interval string `json:"interval,omitempty"`
	Burst    int    `json:"burst,omitempty"`
}

type caddyTLSPolicy struct {
	Subjects []string         `json:"subjects,omitempty"`
	Issuers  []caddyTLSIssuer `json:"issuers,omitempty"`
	OnDemand bool             `json:"on_demand,omitempty"`
}

type caddyTLSIssuer struct {
	Module string `json:"module"`
}

// ──────────────────────── config builder ────────────────────────

func (m *Manager) buildConfig(dynamicBindings map[string]DomainBinding) (caddyConfig, error) {
	merged := make(map[string]DomainBinding, len(m.cfg.StaticBindings)+len(dynamicBindings))
	for _, binding := range m.cfg.StaticBindings {
		domain := normalizeDomain(binding.Domain)
		if domain == "" {
			continue
		}
		merged[domain] = DomainBinding{
			Domain:     domain,
			TenantSlug: strings.TrimSpace(binding.TenantSlug),
		}
	}
	for domain, binding := range dynamicBindings {
		if existing, ok := merged[domain]; ok {
			if strings.TrimSpace(existing.TenantSlug) != strings.TrimSpace(binding.TenantSlug) {
				return caddyConfig{}, fmt.Errorf(
					"caddy: domain binding conflict for %s (static tenant=%q dynamic tenant=%q)",
					domain, existing.TenantSlug, binding.TenantSlug,
				)
			}
		}
		merged[domain] = binding
	}

	domains := make([]string, 0, len(merged))
	for domain := range merged {
		domains = append(domains, domain)
	}
	sort.Strings(domains)

	routes := make([]caddyRoute, 0, len(domains))
	for _, domain := range domains {
		routes = append(routes, m.domainRoute(merged[domain]))
	}

	cfg := caddyConfig{
		Apps: &caddyApps{
			HTTP: &caddyHTTP{
				Servers: map[string]*caddyServer{
					"srv0": {
						Listen: []string{":443", ":80"},
						Routes: routes,
					},
				},
			},
		},
	}

	if len(domains) > 0 || m.cfg.OnDemandEnabled {
		automation := &caddyTLSAutomation{
			Policies: make([]caddyTLSPolicy, 0, 2),
		}
		if len(domains) > 0 {
			automation.Policies = append(automation.Policies, caddyTLSPolicy{
				Subjects: domains,
				Issuers:  []caddyTLSIssuer{{Module: "acme"}},
			})
		}
		if m.cfg.OnDemandEnabled {
			automation.Policies = append(automation.Policies, caddyTLSPolicy{
				OnDemand: true,
				Issuers:  []caddyTLSIssuer{{Module: "acme"}},
			})
			if strings.TrimSpace(m.cfg.OnDemandAskURL) != "" {
				od := &caddyTLSOnDemand{
					Ask: strings.TrimSpace(m.cfg.OnDemandAskURL),
				}
				// NOTE: Some Caddy versions reject on_demand rate_limit fields
				// when loading JSON config. Keep ask-only on-demand for compatibility.
				automation.OnDemand = od
			}
		}
		cfg.Apps.TLS = &caddyTLSApp{Automation: automation}
	}

	return cfg, nil
}

// domainRoute builds a single Caddy route for a domain.
//
// Route branches:
//  1. /api/* -> reverse_proxy backend
//  2. catch-all -> file_server with root public/@tenant_slug/public
//     (fallback to frontend proxy when tenant slug is unavailable)
func (m *Manager) domainRoute(binding DomainBinding) caddyRoute {
	subroutes := []caddyRoute{
		{
			Match: []caddyMatch{
				{Path: []string{"/api/*"}},
			},
			Handle: []caddyHandler{
				{
					Handler:   "reverse_proxy",
					Upstreams: []caddyUpstream{{Dial: m.cfg.BackendAddr}},
				},
			},
		},
	}

	if strings.TrimSpace(binding.TenantSlug) == "" {
		subroutes = append(subroutes, caddyRoute{
			Handle: []caddyHandler{
				{
					Handler:   "reverse_proxy",
					Upstreams: []caddyUpstream{{Dial: m.cfg.FrontendAddr}},
				},
			},
		})
	} else {
		tenantRoot := filepath.Join(m.cfg.PublicRoot, "@"+binding.TenantSlug, "public")
		subroutes = append(subroutes, caddyRoute{
			Handle: []caddyHandler{
				{
					Handler: "file_server",
					Root:    tenantRoot,
				},
			},
		})
	}

	return caddyRoute{
		Match: []caddyMatch{
			{Host: []string{binding.Domain}},
		},
		Handle: []caddyHandler{
			{
				Handler: "subroute",
				Routes:  subroutes,
			},
		},
		Terminal: true,
	}
}

func normalizeDomain(domain string) string {
	d := strings.TrimSpace(strings.ToLower(domain))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	if idx := strings.IndexByte(d, '/'); idx >= 0 {
		d = d[:idx]
	}
	if idx := strings.IndexByte(d, ':'); idx >= 0 {
		d = d[:idx]
	}
	// Wildcard hosts are not supported in current automation flow.
	// They require DNS-01 and can break fixed-domain issuance if mixed in.
	if strings.Contains(d, "*") {
		return ""
	}
	return strings.TrimSpace(d)
}

func cloneBindings(src map[string]DomainBinding) map[string]DomainBinding {
	dst := make(map[string]DomainBinding, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

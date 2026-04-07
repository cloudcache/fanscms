package caddy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
)

// Config holds Caddy integration settings.
type Config struct {
	AdminAPI     string `yaml:"admin_api"`     // Caddy admin API URL, default "http://localhost:2019"
	BackendAddr  string `yaml:"backend_addr"`  // Backend upstream, default "localhost:8080"
	FrontendAddr string `yaml:"frontend_addr"` // Frontend upstream, default "localhost:3000"
	Enabled      bool   `yaml:"enabled"`       // If false, all operations are no-ops (for dev)
}

// Manager handles dynamic Caddy configuration via its admin API.
// It maintains an in-memory list of active domains and rebuilds the full
// Caddy config on every change, posting it to the /load endpoint.
type Manager struct {
	cfg     Config
	mu      sync.Mutex
	domains map[string]struct{}
	client  *http.Client
}

// NewManager creates a new Caddy Manager with the given config.
// Defaults are applied for empty fields.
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
	return &Manager{
		cfg:     cfg,
		domains: make(map[string]struct{}),
		client:  &http.Client{},
	}
}

// AddDomain registers a custom domain in Caddy with automatic TLS.
// If the domain already exists, this is a no-op.
func (m *Manager) AddDomain(domain string) error {
	if !m.cfg.Enabled {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	m.domains[domain] = struct{}{}
	return m.reload()
}

// RemoveDomain removes a custom domain from Caddy.
// If the domain does not exist, this is a no-op.
func (m *Manager) RemoveDomain(domain string) error {
	if !m.cfg.Enabled {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.domains, domain)
	return m.reload()
}

// ListDomains returns all currently configured custom domains.
func (m *Manager) ListDomains() ([]string, error) {
	if !m.cfg.Enabled {
		return nil, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make([]string, 0, len(m.domains))
	for d := range m.domains {
		out = append(out, d)
	}
	return out, nil
}

// SyncDomains reconciles the in-memory domain set with the provided list.
// Typically called at startup to align Caddy with the database state.
func (m *Manager) SyncDomains(domains []string) error {
	if !m.cfg.Enabled {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	m.domains = make(map[string]struct{}, len(domains))
	for _, d := range domains {
		m.domains[d] = struct{}{}
	}
	return m.reload()
}

// reload rebuilds the full Caddy JSON config and POSTs it to /load.
// Must be called with m.mu held.
func (m *Manager) reload() error {
	cfg := m.buildConfig()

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

// caddyConfig is the top-level Caddy JSON configuration.
type caddyConfig struct {
	Apps *caddyApps `json:"apps,omitempty"`
}

type caddyApps struct {
	HTTP *caddyHTTP       `json:"http,omitempty"`
	TLS  *caddyTLSApp     `json:"tls,omitempty"`
}

type caddyHTTP struct {
	Servers map[string]*caddyServer `json:"servers,omitempty"`
}

type caddyServer struct {
	Listen []string      `json:"listen,omitempty"`
	Routes []caddyRoute  `json:"routes,omitempty"`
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
	Handler   string           `json:"handler"`
	Routes    []caddyRoute     `json:"routes,omitempty"`
	Upstreams []caddyUpstream  `json:"upstreams,omitempty"`
}

type caddyUpstream struct {
	Dial string `json:"dial"`
}

type caddyTLSApp struct {
	Automation *caddyTLSAutomation `json:"automation,omitempty"`
}

type caddyTLSAutomation struct {
	Policies []caddyTLSPolicy `json:"policies,omitempty"`
}

type caddyTLSPolicy struct {
	Subjects []string          `json:"subjects,omitempty"`
	Issuers  []caddyTLSIssuer  `json:"issuers,omitempty"`
}

type caddyTLSIssuer struct {
	Module string `json:"module"`
}

// ──────────────────────── config builder ────────────────────────

// buildConfig constructs a full Caddy JSON config from the current domain set.
func (m *Manager) buildConfig() caddyConfig {
	routes := make([]caddyRoute, 0, len(m.domains))

	for domain := range m.domains {
		routes = append(routes, m.domainRoute(domain))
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

	// Add TLS automation for all custom domains.
	if len(m.domains) > 0 {
		subjects := make([]string, 0, len(m.domains))
		for d := range m.domains {
			subjects = append(subjects, d)
		}
		cfg.Apps.TLS = &caddyTLSApp{
			Automation: &caddyTLSAutomation{
				Policies: []caddyTLSPolicy{
					{
						Subjects: subjects,
						Issuers: []caddyTLSIssuer{
							{Module: "acme"},
						},
					},
				},
			},
		}
	}

	return cfg
}

// domainRoute builds a single Caddy route for a custom domain.
// It creates a subroute with two branches:
//   - /api/* -> reverse_proxy to backend
//   - everything else -> reverse_proxy to frontend
func (m *Manager) domainRoute(domain string) caddyRoute {
	return caddyRoute{
		Match: []caddyMatch{
			{Host: []string{domain}},
		},
		Handle: []caddyHandler{
			{
				Handler: "subroute",
				Routes: []caddyRoute{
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
					{
						Handle: []caddyHandler{
							{
								Handler:   "reverse_proxy",
								Upstreams: []caddyUpstream{{Dial: m.cfg.FrontendAddr}},
							},
						},
					},
				},
			},
		},
		Terminal: true,
	}
}

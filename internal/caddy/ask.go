package caddy

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

// AskDecision is the result of on-demand certificate ask validation.
type AskDecision struct {
	Allowed bool
	Reason  string
}

// AskValidator validates whether a domain is eligible for on-demand TLS issuance.
type AskValidator struct {
	db        *gorm.DB
	cfg       Config
	mu        sync.Mutex
	window    map[string]time.Time
	reqCounts map[string]int
}

func NewAskValidator(db *gorm.DB, cfg Config) *AskValidator {
	return &AskValidator{
		db:        db,
		cfg:       cfg,
		window:    make(map[string]time.Time),
		reqCounts: make(map[string]int),
	}
}

func (v *AskValidator) Check(ctx context.Context, remoteIP string, domain string) (*AskDecision, error) {
	domain = normalizeDomain(domain)
	if domain == "" {
		return &AskDecision{Allowed: false, Reason: "empty_domain"}, nil
	}

	if !v.allowIP(remoteIP) {
		return &AskDecision{Allowed: false, Reason: "ip_not_allowed"}, nil
	}
	if !v.allowRate(remoteIP) {
		return &AskDecision{Allowed: false, Reason: "rate_limited"}, nil
	}
	if !v.allowSuffix(domain) {
		return &AskDecision{Allowed: false, Reason: "suffix_not_allowed"}, nil
	}

	// Platform domain itself (bare + www + app) is always allowed.
	if v.isPlatformDomain(domain) {
		return &AskDecision{Allowed: true, Reason: "platform_domain"}, nil
	}

	var count int64
	err := v.db.WithContext(ctx).
		Table("tenant_domains AS td").
		Joins("JOIN tenants t ON t.id = td.tenant_id AND t.deleted_at IS NULL").
		Where("td.domain = ? AND td.ssl_status IN ('active','verifying','provisioning')", domain).
		Count(&count).Error
	if err != nil {
		return nil, err
	}
	if count == 0 {
		allowed, err := v.allowPlatformSubdomain(ctx, domain)
		if err != nil {
			return nil, err
		}
		if !allowed {
			return &AskDecision{Allowed: false, Reason: "domain_not_bound"}, nil
		}
	}
	return &AskDecision{Allowed: true, Reason: "ok"}, nil
}

// isPlatformDomain returns true if the domain is the platform domain itself
// or a well-known platform subdomain (www, app). These always get certificates
// regardless of whether any tenant exists.
func (v *AskValidator) isPlatformDomain(domain string) bool {
	pd := strings.TrimSpace(strings.ToLower(v.cfg.PlatformDomain))
	if pd == "" {
		return false
	}
	// Bare domain: 263x.com
	if domain == pd {
		return true
	}
	// Well-known platform subdomains: www.263x.com, app.263x.com
	if domain == "www."+pd || domain == "app."+pd {
		return true
	}
	return false
}

func (v *AskValidator) allowPlatformSubdomain(ctx context.Context, domain string) (bool, error) {
	platformDomain := strings.TrimSpace(strings.ToLower(v.cfg.PlatformDomain))
	if platformDomain == "" {
		return false, nil
	}
	suffix := "." + platformDomain
	if !strings.HasSuffix(domain, suffix) {
		return false, nil
	}
	subdomain := strings.TrimSuffix(domain, suffix)
	if subdomain == "" || subdomain == "www" || strings.Contains(subdomain, ".") {
		return false, nil
	}

	var count int64
	err := v.db.WithContext(ctx).
		Table("tenants AS t").
		Where("t.deleted_at IS NULL").
		Where("LOWER(COALESCE(NULLIF(t.platform_subdomain, ''), t.slug)) = ?", subdomain).
		Count(&count).Error
	if err != nil {
		// Backward compatibility: older schemas may not have platform_subdomain yet.
		if strings.Contains(strings.ToLower(err.Error()), "platform_subdomain") {
			err = v.db.WithContext(ctx).
				Table("tenants AS t").
				Where("t.deleted_at IS NULL").
				Where("LOWER(t.slug) = ?", subdomain).
				Count(&count).Error
		}
	}
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (v *AskValidator) allowSuffix(domain string) bool {
	if len(v.cfg.OnDemandAllowSuffix) == 0 {
		return true
	}
	domain = strings.ToLower(strings.TrimSpace(domain))
	for _, suffix := range v.cfg.OnDemandAllowSuffix {
		s := strings.ToLower(strings.TrimSpace(suffix))
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, ".") {
			if strings.HasSuffix(domain, s) {
				return true
			}
			continue
		}
		if domain == s || strings.HasSuffix(domain, "."+s) {
			return true
		}
	}
	return false
}

func (v *AskValidator) allowIP(remoteIP string) bool {
	if len(v.cfg.OnDemandAllowedIPs) == 0 {
		return true
	}
	ip := strings.TrimSpace(remoteIP)
	if ip == "" {
		return false
	}
	for _, allowed := range v.cfg.OnDemandAllowedIPs {
		raw := strings.TrimSpace(allowed)
		if raw == "" {
			continue
		}
		if raw == ip {
			return true
		}
		if _, cidr, err := net.ParseCIDR(raw); err == nil {
			parsed := net.ParseIP(ip)
			if parsed != nil && cidr.Contains(parsed) {
				return true
			}
		}
	}
	return false
}

func (v *AskValidator) allowRate(remoteIP string) bool {
	limit := v.cfg.OnDemandRateLimit
	if limit <= 0 {
		return true
	}
	key := strings.TrimSpace(remoteIP)
	if key == "" {
		key = "unknown"
	}

	now := time.Now()
	v.mu.Lock()
	defer v.mu.Unlock()

	start, ok := v.window[key]
	if !ok || now.Sub(start) >= time.Minute {
		v.window[key] = now
		v.reqCounts[key] = 0
	}
	v.reqCounts[key]++
	return v.reqCounts[key] <= limit
}

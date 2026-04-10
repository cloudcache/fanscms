package caddy

import (
	"context"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type askTenant struct {
	ID                uint64 `gorm:"primaryKey;autoIncrement"`
	Slug              string
	PlatformSubdomain string
	DeletedAt         gorm.DeletedAt `gorm:"index"`
}

func (askTenant) TableName() string { return "tenants" }

type askDomain struct {
	ID        uint64 `gorm:"primaryKey;autoIncrement"`
	TenantID  uint64
	Domain    string
	SSLStatus string
}

func (askDomain) TableName() string { return "tenant_domains" }

func setupAskDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&askTenant{}, &askDomain{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db.Create(&askTenant{ID: 1, Slug: "platform", PlatformSubdomain: "platform"})
	db.Create(&askTenant{ID: 2, Slug: "writer", PlatformSubdomain: "writer"})
	db.Create(&askDomain{TenantID: 1, Domain: "platform.example.com", SSLStatus: "active"})
	return db
}

func TestAskValidatorAllowBoundDomain(t *testing.T) {
	db := setupAskDB(t)
	v := NewAskValidator(db, Config{})

	decision, err := v.Check(context.Background(), "127.0.0.1", "platform.example.com")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !decision.Allowed {
		t.Fatalf("expected allowed, got reason=%s", decision.Reason)
	}
}

func TestAskValidatorRejectUnboundDomain(t *testing.T) {
	db := setupAskDB(t)
	v := NewAskValidator(db, Config{})

	decision, err := v.Check(context.Background(), "127.0.0.1", "unknown.example.com")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if decision.Allowed {
		t.Fatalf("expected denied for unbound domain")
	}
	if decision.Reason != "domain_not_bound" {
		t.Fatalf("expected reason domain_not_bound, got %s", decision.Reason)
	}
}

func TestAskValidatorSuffixAllowlist(t *testing.T) {
	db := setupAskDB(t)
	v := NewAskValidator(db, Config{
		OnDemandAllowSuffix: []string{".example.com"},
	})

	decision, err := v.Check(context.Background(), "127.0.0.1", "platform.example.com")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !decision.Allowed {
		t.Fatalf("expected allowed with matching suffix, got %s", decision.Reason)
	}

	decision, err = v.Check(context.Background(), "127.0.0.1", "platform.other.com")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if decision.Allowed || decision.Reason != "suffix_not_allowed" {
		t.Fatalf("expected suffix_not_allowed, got allowed=%v reason=%s", decision.Allowed, decision.Reason)
	}
}

func TestAskValidatorAllowedIP(t *testing.T) {
	db := setupAskDB(t)
	v := NewAskValidator(db, Config{
		OnDemandAllowedIPs: []string{"10.0.0.0/8", "127.0.0.1"},
	})

	decision, err := v.Check(context.Background(), "127.0.0.1", "platform.example.com")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !decision.Allowed {
		t.Fatalf("expected allow for listed IP")
	}

	decision, err = v.Check(context.Background(), "192.168.1.10", "platform.example.com")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if decision.Allowed || decision.Reason != "ip_not_allowed" {
		t.Fatalf("expected ip_not_allowed, got allowed=%v reason=%s", decision.Allowed, decision.Reason)
	}
}

func TestAskValidatorRateLimit(t *testing.T) {
	db := setupAskDB(t)
	v := NewAskValidator(db, Config{
		OnDemandRateLimit: 2,
	})

	for i := 0; i < 2; i++ {
		decision, err := v.Check(context.Background(), "127.0.0.1", "platform.example.com")
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		if !decision.Allowed {
			t.Fatalf("request %d should be allowed", i+1)
		}
	}

	decision, err := v.Check(context.Background(), "127.0.0.1", "platform.example.com")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if decision.Allowed || decision.Reason != "rate_limited" {
		t.Fatalf("expected rate_limited, got allowed=%v reason=%s", decision.Allowed, decision.Reason)
	}

	// Force next window.
	v.mu.Lock()
	v.window["127.0.0.1"] = time.Now().Add(-2 * time.Minute)
	v.mu.Unlock()

	decision, err = v.Check(context.Background(), "127.0.0.1", "platform.example.com")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !decision.Allowed {
		t.Fatalf("expected allowed after window reset, got %s", decision.Reason)
	}
}

func TestAskValidatorAllowPlatformSubdomainWithoutTenantDomainBinding(t *testing.T) {
	db := setupAskDB(t)
	v := NewAskValidator(db, Config{
		PlatformDomain: "example.com",
	})

	decision, err := v.Check(context.Background(), "127.0.0.1", "writer.example.com")
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !decision.Allowed {
		t.Fatalf("expected allow for platform subdomain host, got reason=%s", decision.Reason)
	}
}

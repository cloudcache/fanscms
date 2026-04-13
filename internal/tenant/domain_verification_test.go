package tenant

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type domainTestTenant struct {
	ID        uint64 `gorm:"primaryKey;autoIncrement"`
	UUID      string `gorm:"type:varchar(36)"`
	CreatorID uint64
	Slug      string         `gorm:"type:varchar(64)"`
	Name      string         `gorm:"type:varchar(255)"`
	Plan      string         `gorm:"type:varchar(20)"`
	Status    string         `gorm:"type:varchar(20)"`
	Language  string         `gorm:"type:varchar(10)"`
	Timezone  string         `gorm:"type:varchar(64)"`
	Locale    string         `gorm:"type:varchar(10)"`
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

func (domainTestTenant) TableName() string { return "tenants" }

type domainTestDomain struct {
	ID          uint64 `gorm:"primaryKey;autoIncrement"`
	TenantID    uint64
	Domain      string
	IsPrimary   bool
	VerifyToken string
	SSLStatus   string
	VerifiedAt  *time.Time
	LastCheckAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   gorm.DeletedAt `gorm:"index"`
}

func (domainTestDomain) TableName() string { return "tenant_domains" }

func setupDomainServiceDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&domainTestTenant{}, &domainTestDomain{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	tenant := &domainTestTenant{
		ID:        1,
		UUID:      "tenant-domain-1",
		CreatorID: 1,
		Slug:      "platform",
		Name:      "Platform",
		Plan:      "creator_pro",
		Status:    "active",
		Language:  "zh",
		Timezone:  "Asia/Shanghai",
		Locale:    "zh-CN",
	}
	if err := db.Create(tenant).Error; err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	return db
}

func TestAddDomain_ShouldReturnTXTVerificationHints(t *testing.T) {
	db := setupDomainServiceDB(t)
	svc := NewService(db)

	domain, err := svc.AddDomain(context.Background(), 1, "https://Example.COM/path")
	if err != nil {
		t.Fatalf("AddDomain: %v", err)
	}
	if domain.Domain != "example.com" {
		t.Fatalf("expected normalized domain example.com, got %s", domain.Domain)
	}
	if domain.VerifyRecordType != "TXT" {
		t.Fatalf("expected TXT record type, got %s", domain.VerifyRecordType)
	}
	if domain.VerifyRecordName != "_cms-verify.example.com" {
		t.Fatalf("unexpected verify record name: %s", domain.VerifyRecordName)
	}
	if domain.VerifyRecordValue == "" {
		t.Fatalf("expected non-empty verify record value")
	}
}

func TestVerifyDomain_SuccessByTXTRecord(t *testing.T) {
	db := setupDomainServiceDB(t)
	td := &domainTestDomain{
		ID:          11,
		TenantID:    1,
		Domain:      "verify.example.com",
		VerifyToken: "token-123",
		SSLStatus:   "pending",
	}
	if err := db.Create(td).Error; err != nil {
		t.Fatalf("create domain: %v", err)
	}

	svc := NewService(db)
	svc.lookupTXT = func(_ context.Context, host string) ([]string, error) {
		if host == "_cms-verify.verify.example.com" {
			return []string{"token-123"}, nil
		}
		return nil, nil
	}

	domain, err := svc.VerifyDomain(context.Background(), 1, 11)
	if err != nil {
		t.Fatalf("VerifyDomain: %v", err)
	}
	if domain.SSLStatus != "active" {
		t.Fatalf("expected ssl_status=active, got %s", domain.SSLStatus)
	}
	if domain.VerifiedAt == nil {
		t.Fatalf("expected verified_at populated")
	}
	if domain.LastCheckAt == nil {
		t.Fatalf("expected last_check_at populated")
	}
}

func TestVerifyDomain_FailWhenTXTTokenMissing(t *testing.T) {
	db := setupDomainServiceDB(t)
	td := &domainTestDomain{
		ID:          12,
		TenantID:    1,
		Domain:      "missing.example.com",
		VerifyToken: "token-abc",
		SSLStatus:   "pending",
	}
	if err := db.Create(td).Error; err != nil {
		t.Fatalf("create domain: %v", err)
	}

	svc := NewService(db)
	svc.lookupTXT = func(_ context.Context, host string) ([]string, error) {
		if host == "_cms-verify.missing.example.com" {
			return []string{"wrong-token"}, nil
		}
		return nil, nil
	}

	_, err := svc.VerifyDomain(context.Background(), 1, 12)
	if err == nil {
		t.Fatalf("expected verification error")
	}
	if !errors.Is(err, ErrDomainTXTRecordNotFound) {
		t.Fatalf("expected ErrDomainTXTRecordNotFound, got %v", err)
	}

	var refreshed domainTestDomain
	if err := db.First(&refreshed, 12).Error; err != nil {
		t.Fatalf("reload domain: %v", err)
	}
	if refreshed.SSLStatus != "pending" {
		t.Fatalf("expected ssl_status remains pending, got %s", refreshed.SSLStatus)
	}
	if refreshed.LastCheckAt == nil {
		t.Fatalf("expected last_check_at updated")
	}
}

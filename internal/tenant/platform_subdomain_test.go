package tenant

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type subdomainTestTenant struct {
	ID                uint64 `gorm:"primaryKey;autoIncrement"`
	UUID              string
	CreatorID         uint64
	Slug              string
	PlatformSubdomain string
	Name              string
	Plan              string
	Status            string
	Language          string
	Timezone          string
	Locale            string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	DeletedAt         gorm.DeletedAt `gorm:"index"`
}

func (subdomainTestTenant) TableName() string { return "tenants" }

type subdomainTestDomain struct {
	ID        uint64 `gorm:"primaryKey;autoIncrement"`
	TenantID  uint64
	Domain    string
	SSLStatus string
}

func (subdomainTestDomain) TableName() string { return "tenant_domains" }

func setupSubdomainService(t *testing.T) *Service {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&subdomainTestTenant{}, &subdomainTestDomain{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewService(db)
}

func TestUpdateSite_NormalizesPlatformSubdomain(t *testing.T) {
	svc := setupSubdomainService(t)

	if err := svc.db.Create(&subdomainTestTenant{
		ID:                1,
		UUID:              "tenant-1",
		CreatorID:         11,
		Slug:              "alice",
		PlatformSubdomain: "alice",
		Name:              "Alice",
		Plan:              "free",
		Status:            "active",
		Language:          "zh",
		Timezone:          "Asia/Shanghai",
		Locale:            "zh-CN",
	}).Error; err != nil {
		t.Fatalf("seed tenant1: %v", err)
	}
	if err := svc.db.Create(&subdomainTestTenant{
		ID:                2,
		UUID:              "tenant-2",
		CreatorID:         22,
		Slug:              "bob",
		PlatformSubdomain: "bob",
		Name:              "Bob",
		Plan:              "free",
		Status:            "active",
		Language:          "zh",
		Timezone:          "Asia/Shanghai",
		Locale:            "zh-CN",
	}).Error; err != nil {
		t.Fatalf("seed tenant2: %v", err)
	}

	raw := "Docs-Team"
	updated, err := svc.UpdateSite(context.Background(), 1, &UpdateSiteRequest{
		PlatformSubdomain: &raw,
	})
	if err != nil {
		t.Fatalf("UpdateSite normalize: %v", err)
	}
	if updated.PlatformSubdomain != "docs-team" {
		t.Fatalf("expected docs-team, got %q", updated.PlatformSubdomain)
	}

	taken := "bob"
	if _, err := svc.UpdateSite(context.Background(), 1, &UpdateSiteRequest{
		PlatformSubdomain: &taken,
	}); err == nil {
		t.Fatalf("expected duplicate subdomain error")
	}
}

func TestGetByPlatformSubdomain_FallbackToSlug(t *testing.T) {
	svc := setupSubdomainService(t)
	if err := svc.db.Create(&subdomainTestTenant{
		ID:        9,
		UUID:      "tenant-9",
		CreatorID: 99,
		Slug:      "platform",
		Name:      "Platform",
		Plan:      "enterprise",
		Status:    "active",
		Language:  "zh",
		Timezone:  "Asia/Shanghai",
		Locale:    "zh-CN",
	}).Error; err != nil {
		t.Fatalf("seed tenant: %v", err)
	}

	got, err := svc.GetByPlatformSubdomain(context.Background(), "platform")
	if err != nil {
		t.Fatalf("GetByPlatformSubdomain: %v", err)
	}
	if got.ID != 9 {
		t.Fatalf("expected tenant 9, got %d", got.ID)
	}
}

func TestMiddleware_ResolvesConfiguredPlatformSubdomain(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := setupSubdomainService(t)
	if err := svc.db.Create(&subdomainTestTenant{
		ID:                3,
		UUID:              "tenant-3",
		CreatorID:         33,
		Slug:              "writer",
		PlatformSubdomain: "docs",
		Name:              "Writer",
		Plan:              "free",
		Status:            "active",
		Language:          "zh",
		Timezone:          "Asia/Shanghai",
		Locale:            "zh-CN",
	}).Error; err != nil {
		t.Fatalf("seed tenant: %v", err)
	}

	r := gin.New()
	r.Use(Middleware(svc, "example.com"))
	r.GET("/check", func(c *gin.Context) {
		tenantID, _ := GetTenantID(c)
		c.JSON(http.StatusOK, gin.H{"tenant_id": tenantID})
	})

	req := httptest.NewRequest(http.MethodGet, "/check", nil)
	req.Host = "docs.example.com"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var body map[string]uint64
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["tenant_id"] != 3 {
		t.Fatalf("expected tenant_id=3, got %d", body["tenant_id"])
	}
}

func TestMiddleware_SkipsLookupWhenHostIsIP(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := setupSubdomainService(t)

	r := gin.New()
	r.Use(Middleware(svc, "263x.com"))
	r.GET("/check", func(c *gin.Context) {
		tenantID, _ := GetTenantID(c)
		c.JSON(http.StatusOK, gin.H{"tenant_id": tenantID})
	})

	req := httptest.NewRequest(http.MethodGet, "/check", nil)
	req.Host = "69.197.131.122"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var body map[string]uint64
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["tenant_id"] != 1 {
		t.Fatalf("expected fallback tenant_id=1 for IP host, got %d", body["tenant_id"])
	}
}

func TestMiddleware_TreatsAppSubdomainAsPlatformAggregate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := setupSubdomainService(t)

	r := gin.New()
	r.Use(Middleware(svc, "263x.com"))
	r.GET("/check", func(c *gin.Context) {
		tenantID, _ := GetTenantID(c)
		c.JSON(http.StatusOK, gin.H{"tenant_id": tenantID})
	})

	req := httptest.NewRequest(http.MethodGet, "/check", nil)
	req.Host = "app.263x.com"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	var body map[string]uint64
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["tenant_id"] != 0 {
		t.Fatalf("expected platform aggregate tenant_id=0 for app subdomain, got %d", body["tenant_id"])
	}
}

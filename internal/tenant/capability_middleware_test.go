package tenant

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cms/internal/plangate"
	"cms/pkg/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type testTenant struct {
	ID        uint64  `gorm:"primaryKey;autoIncrement"`
	UUID      string  `gorm:"type:varchar(36)"`
	CreatorID uint64  `gorm:"index"`
	Slug      string  `gorm:"type:varchar(64)"`
	Name      string  `gorm:"type:varchar(255)"`
	Plan          string     `gorm:"type:varchar(20)"`
	PlanID        *uint      `gorm:"column:plan_id"`
	PlanExpiresAt *time.Time `gorm:"column:plan_expires_at"`
	Status        string     `gorm:"type:varchar(20)"`
	Language  string  `gorm:"type:varchar(10)"`
	Timezone  string  `gorm:"type:varchar(64)"`
	Locale    string  `gorm:"type:varchar(10)"`
	Settings  *string `gorm:"type:text"`
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

func (testTenant) TableName() string { return "tenants" }

type testTenantDomain struct {
	ID          uint64 `gorm:"primaryKey;autoIncrement"`
	TenantID    uint64 `gorm:"index"`
	Domain      string `gorm:"type:varchar(255)"`
	IsPrimary   bool
	VerifyToken string `gorm:"type:varchar(64)"`
	SSLStatus   string `gorm:"type:varchar(32)"`
	VerifiedAt  *time.Time
	LastCheckAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   gorm.DeletedAt `gorm:"index"`
}

func (testTenantDomain) TableName() string { return "tenant_domains" }

type testVisitorPlan struct {
	ID       uint64 `gorm:"primaryKey;autoIncrement"`
	TenantID uint64 `gorm:"index"`
	Status   string `gorm:"type:varchar(20)"`
}

func (testVisitorPlan) TableName() string { return "visitor_plans" }

type testContent struct {
	ID        uint64         `gorm:"primaryKey;autoIncrement"`
	TenantID  uint64         `gorm:"index"`
	Type      string         `gorm:"type:varchar(20)"`
	Slug      string         `gorm:"type:varchar(255)"`
	Status    string         `gorm:"type:varchar(20)"`
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

func (testContent) TableName() string { return "contents" }

type testCapabilityCatalog struct {
	ID          uint64  `gorm:"primaryKey;autoIncrement"`
	Code        string  `gorm:"type:varchar(128);uniqueIndex"`
	Name        string  `gorm:"type:varchar(128)"`
	Layer       string  `gorm:"type:varchar(16)"`
	Resource    string  `gorm:"type:varchar(64)"`
	Operation   string  `gorm:"type:varchar(64)"`
	Scope       *string `gorm:"type:varchar(16)"`
	QuotaKey    *string `gorm:"type:varchar(64)"`
	Description *string `gorm:"type:text"`
	Status      string  `gorm:"type:varchar(16)"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (testCapabilityCatalog) TableName() string { return "capability_catalog" }

type testRoleCapability struct {
	ID             uint64 `gorm:"primaryKey;autoIncrement"`
	RoleName       string `gorm:"type:varchar(64);index"`
	CapabilityCode string `gorm:"type:varchar(128)"`
	Effect         string `gorm:"type:varchar(16)"`
}

func (testRoleCapability) TableName() string { return "role_capabilities" }

type testCreatorPlanCapability struct {
	ID             uint64 `gorm:"primaryKey;autoIncrement"`
	PlanID         uint
	CapabilityCode string `gorm:"type:varchar(128)"`
	Effect         string `gorm:"type:varchar(16)"`
}

func (testCreatorPlanCapability) TableName() string { return "creator_plan_capabilities" }

type capabilityTestEnv struct {
	router  *gin.Engine
	handler *Handler
}

type capabilityTestOptions struct {
	role          string
	tenantPlan    string
	tenantPlanID  uint
	roleEffects   map[string]string
	planOverrides map[string]string
}

func setupCapabilityTestEnv(t *testing.T, opt capabilityTestOptions) *capabilityTestEnv {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}

	if err := db.AutoMigrate(
		&testTenant{},
		&testTenantDomain{},
		&testVisitorPlan{},
		&testContent{},
		&plangate.CreatorPlan{},
		&testCapabilityCatalog{},
		&testRoleCapability{},
		&testCreatorPlanCapability{},
	); err != nil {
		t.Fatalf("auto migrate failed: %v", err)
	}

	freeFeatures := `{"storage_mb":500,"custom_domains":0,"visitor_plans":0,"custom_pages":0,"collaborators":0,"custom_payment":false,"custom_ads":false,"custom_branding":false,"paid_themes":false,"api_access":false,"priority_build":false,"multi_language":false}`
	proFeatures := `{"storage_mb":5120,"custom_domains":1,"visitor_plans":3,"custom_pages":3,"collaborators":0,"custom_payment":false,"custom_ads":false,"custom_branding":true,"paid_themes":true,"api_access":false,"priority_build":false,"multi_language":true}`
	bizFeatures := `{"storage_mb":51200,"custom_domains":3,"visitor_plans":10,"custom_pages":-1,"collaborators":3,"custom_payment":true,"custom_ads":true,"custom_branding":true,"paid_themes":true,"api_access":true,"priority_build":true,"multi_language":true}`

	db.Create(&plangate.CreatorPlan{ID: 1, Name: "Free", Slug: "free", Features: freeFeatures, Status: "active", IsDefault: true})
	db.Create(&plangate.CreatorPlan{ID: 2, Name: "Pro", Slug: "pro", Features: proFeatures, Status: "active"})
	db.Create(&plangate.CreatorPlan{ID: 3, Name: "Business", Slug: "business", Features: bizFeatures, Status: "active"})

	tenant := &testTenant{
		UUID:      "tenant-test-uuid",
		CreatorID: 1,
		Slug:      "tenant-test",
		Name:      "Tenant Test",
		Plan:      opt.tenantPlan,
		PlanID:    &opt.tenantPlanID,
		Status:    "active",
		Language:  "zh",
		Timezone:  "Asia/Shanghai",
		Locale:    "zh-CN",
	}
	if err := db.Create(tenant).Error; err != nil {
		t.Fatalf("create tenant failed: %v", err)
	}

	qPayment := "custom_payment"
	caps := []testCapabilityCatalog{
		{Code: "menu.creator.settings.payment", Name: "payment menu", Layer: "menu", Resource: "creator_menu", Operation: "view", QuotaKey: &qPayment, Status: "active"},
		{Code: "action.domain.create", Name: "domain create", Layer: "action", Resource: "domain", Operation: "create", Status: "active"},
		{Code: "action.design.update", Name: "design update", Layer: "action", Resource: "design", Operation: "update", Status: "active"},
		{Code: "action.payment.custom_config", Name: "payment config", Layer: "action", Resource: "payment", Operation: "update", QuotaKey: &qPayment, Status: "active"},
		{Code: "action.theme.install_paid", Name: "theme paid install", Layer: "action", Resource: "theme", Operation: "install_paid", QuotaKey: ptr("paid_themes"), Status: "active"},
		{Code: "action.template.write", Name: "template write", Layer: "action", Resource: "template", Operation: "write", Status: "active"},
		{Code: "action.site.localization.update", Name: "site localization update", Layer: "action", Resource: "site", Operation: "update_localization", QuotaKey: ptr("multi_language"), Status: "active"},
	}
	for _, c := range caps {
		row := c
		if err := db.Create(&row).Error; err != nil {
			t.Fatalf("create capability failed: %v", err)
		}
	}

	codes := []string{
		"menu.creator.settings.payment",
		"action.domain.create",
		"action.design.update",
		"action.payment.custom_config",
		"action.theme.install_paid",
		"action.template.write",
		"action.site.localization.update",
	}
	for _, code := range codes {
		effect := "allow"
		if v, ok := opt.roleEffects[code]; ok {
			effect = v
		}
		if err := db.Create(&testRoleCapability{
			RoleName:       opt.role,
			CapabilityCode: code,
			Effect:         effect,
		}).Error; err != nil {
			t.Fatalf("create role capability failed: %v", err)
		}
	}

	for code, effect := range opt.planOverrides {
		if err := db.Create(&testCreatorPlanCapability{
			PlanID:         opt.tenantPlanID,
			CapabilityCode: code,
			Effect:         effect,
		}).Error; err != nil {
			t.Fatalf("create plan capability failed: %v", err)
		}
	}

	service := NewService(db)
	handler := NewHandler(service, db, "", "example.com", nil, nil, plangate.NewGate(db), nil, nil, nil)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	creator := v1.Group("/creator")
	creator.Use(func(c *gin.Context) {
		c.Set(middleware.CtxKeyUserID, uint64(1))
		c.Set(middleware.CtxKeyRole, opt.role)
		c.Next()
	})
	creator.POST("/domains", handler.RequireCapability("action.domain.create"), handler.AddDomain)
	creator.PUT("/site/design", handler.RequireCapability("action.design.update"), handler.UpdateDesign)
	creator.PUT("/payment-settings", handler.RequireCapability("action.payment.custom_config"), handler.CreatorUpdatePaymentSettings)
	creator.PUT("/site/localization", handler.RequireCapability("action.site.localization.update"), handler.UpdateLocalization)
	creator.GET("/permissions", handler.CreatorGetPermissions)

	// Seed published pages used by localization.home_slugs validation.
	db.Create(&testContent{TenantID: 1, Type: "page", Slug: "home-zh", Status: "published"})
	db.Create(&testContent{TenantID: 1, Type: "page", Slug: "home-en", Status: "published"})

	return &capabilityTestEnv{router: r, handler: handler}
}

func parseResp(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("invalid json response: %v, body=%s", err, rec.Body.String())
	}
	return m
}

func TestRequireCapability_DomainDeniedByRole(t *testing.T) {
	env := setupCapabilityTestEnv(t, capabilityTestOptions{
		role:         "creator",
		tenantPlan:   "creator_pro",
		tenantPlanID: 2,
		roleEffects: map[string]string{
			"action.domain.create": "deny",
		},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/creator/domains", bytes.NewBufferString(`{"domain":"a.example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d body=%s", rec.Code, rec.Body.String())
	}
	resp := parseResp(t, rec)
	if int(resp["code"].(float64)) != 40301 {
		t.Fatalf("expected biz code 40301, got %v", resp["code"])
	}
}

func TestRequireCapability_DomainFallsThroughToQuotaGate(t *testing.T) {
	env := setupCapabilityTestEnv(t, capabilityTestOptions{
		role:         "creator",
		tenantPlan:   "free",
		tenantPlanID: 1,
		roleEffects:  map[string]string{},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/creator/domains", bytes.NewBufferString(`{"domain":"a.example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d body=%s", rec.Code, rec.Body.String())
	}
	resp := parseResp(t, rec)
	if int(resp["code"].(float64)) != 40310 {
		t.Fatalf("expected biz code 40310, got %v", resp["code"])
	}
	data := resp["data"].(map[string]any)
	if data["feature"] != "custom_domains" {
		t.Fatalf("expected feature custom_domains, got %v", data["feature"])
	}
}

func TestRequireCapability_DomainAllowedByPlanIDDespiteLegacyPlanString(t *testing.T) {
	env := setupCapabilityTestEnv(t, capabilityTestOptions{
		role:         "creator",
		tenantPlan:   "free",
		tenantPlanID: 2,
		roleEffects:  map[string]string{},
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/creator/domains", bytes.NewBufferString(`{"domain":"a.example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	resp := parseResp(t, rec)
	if int(resp["code"].(float64)) != 0 {
		t.Fatalf("expected success code 0, got %v", resp["code"])
	}
	data := resp["data"].(map[string]any)
	if data["domain"] != "a.example.com" {
		t.Fatalf("expected normalized domain a.example.com, got %v", data["domain"])
	}
}

func TestRequireCapability_DesignDeniedByRole(t *testing.T) {
	env := setupCapabilityTestEnv(t, capabilityTestOptions{
		role:         "creator",
		tenantPlan:   "creator_pro",
		tenantPlanID: 2,
		roleEffects: map[string]string{
			"action.design.update": "deny",
		},
	})

	req := httptest.NewRequest(http.MethodPut, "/api/v1/creator/site/design", bytes.NewBufferString(`{"theme_name":"default"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d body=%s", rec.Code, rec.Body.String())
	}
	resp := parseResp(t, rec)
	if int(resp["code"].(float64)) != 40301 {
		t.Fatalf("expected biz code 40301, got %v", resp["code"])
	}
}

func TestRequireCapability_PaymentDeniedByPlan(t *testing.T) {
	env := setupCapabilityTestEnv(t, capabilityTestOptions{
		role:         "creator",
		tenantPlan:   "free",
		tenantPlanID: 1,
		roleEffects:  map[string]string{},
	})

	req := httptest.NewRequest(http.MethodPut, "/api/v1/creator/payment-settings", bytes.NewBufferString(`{"provider":"stripe","secret_key":"sk_test_xxx"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d body=%s", rec.Code, rec.Body.String())
	}
	resp := parseResp(t, rec)
	if int(resp["code"].(float64)) != 40310 {
		t.Fatalf("expected biz code 40310, got %v", resp["code"])
	}
	data := resp["data"].(map[string]any)
	if data["feature"] != "custom_payment" {
		t.Fatalf("expected feature custom_payment, got %v", data["feature"])
	}
}

func TestRequireCapability_PaymentAllowedForBusiness(t *testing.T) {
	env := setupCapabilityTestEnv(t, capabilityTestOptions{
		role:         "creator",
		tenantPlan:   "enterprise",
		tenantPlanID: 3,
		roleEffects:  map[string]string{},
	})

	req := httptest.NewRequest(http.MethodPut, "/api/v1/creator/payment-settings", bytes.NewBufferString(`{"provider":"stripe","secret_key":"sk_test_xxx"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	resp := parseResp(t, rec)
	if int(resp["code"].(float64)) != 0 {
		t.Fatalf("expected biz code 0, got %v", resp["code"])
	}
}

func TestEvaluateCapability_ThemeInstallPaidDeniedForFree(t *testing.T) {
	env := setupCapabilityTestEnv(t, capabilityTestOptions{
		role:         "creator",
		tenantPlan:   "free",
		tenantPlanID: 1,
		roleEffects:  map[string]string{},
	})

	decision, err := env.handler.evaluateCapability(context.Background(), 1, "creator", "action.theme.install_paid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if decision.Allowed {
		t.Fatalf("expected denied for free plan")
	}
	if decision.GateResult == nil || decision.GateResult.Feature != "paid_themes" {
		t.Fatalf("expected gate result feature paid_themes, got %#v", decision.GateResult)
	}
}

func TestEvaluateCapability_ThemeInstallPaidAllowedForPro(t *testing.T) {
	env := setupCapabilityTestEnv(t, capabilityTestOptions{
		role:         "creator",
		tenantPlan:   "creator_pro",
		tenantPlanID: 2,
		roleEffects:  map[string]string{},
	})

	decision, err := env.handler.evaluateCapability(context.Background(), 1, "creator", "action.theme.install_paid")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !decision.Allowed {
		t.Fatalf("expected allowed for pro plan")
	}
}

func TestCreatorGetPermissions_FreePlanHidesPaymentMenu(t *testing.T) {
	env := setupCapabilityTestEnv(t, capabilityTestOptions{
		role:         "creator",
		tenantPlan:   "free",
		tenantPlanID: 1,
		roleEffects:  map[string]string{},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/creator/permissions", nil)
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	resp := parseResp(t, rec)
	data := resp["data"].(map[string]any)
	menus := data["menus"].([]any)
	for _, m := range menus {
		if m.(string) == "menu.creator.settings.payment" {
			t.Fatalf("free plan should not include payment menu")
		}
	}
}

func TestCreatorGetPermissions_BusinessShowsPaymentMenu(t *testing.T) {
	env := setupCapabilityTestEnv(t, capabilityTestOptions{
		role:         "creator",
		tenantPlan:   "enterprise",
		tenantPlanID: 3,
		roleEffects:  map[string]string{},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/creator/permissions", nil)
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	resp := parseResp(t, rec)
	data := resp["data"].(map[string]any)
	menus := data["menus"].([]any)
	found := false
	for _, m := range menus {
		if m.(string) == "menu.creator.settings.payment" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("business plan should include payment menu")
	}
}

func TestRequireCapability_LocalizationDeniedForFree(t *testing.T) {
	env := setupCapabilityTestEnv(t, capabilityTestOptions{
		role:         "creator",
		tenantPlan:   "free",
		tenantPlanID: 1,
		roleEffects:  map[string]string{},
	})

	req := httptest.NewRequest(http.MethodPut, "/api/v1/creator/site/localization", bytes.NewBufferString(`{
		"enabled": true,
		"supported_languages": ["zh","en"],
		"default_language": "zh",
		"auto_detect": true,
		"home_slugs": {"zh":"home-zh","en":"home-en"}
	}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d body=%s", rec.Code, rec.Body.String())
	}
	resp := parseResp(t, rec)
	if int(resp["code"].(float64)) != 40310 {
		t.Fatalf("expected biz code 40310, got %v", resp["code"])
	}
	data := resp["data"].(map[string]any)
	if data["feature"] != "multi_language" {
		t.Fatalf("expected feature multi_language, got %v", data["feature"])
	}
}

func TestRequireCapability_LocalizationAllowedForBusiness(t *testing.T) {
	env := setupCapabilityTestEnv(t, capabilityTestOptions{
		role:         "creator",
		tenantPlan:   "enterprise",
		tenantPlanID: 3,
		roleEffects:  map[string]string{},
	})

	req := httptest.NewRequest(http.MethodPut, "/api/v1/creator/site/localization", bytes.NewBufferString(`{
		"enabled": true,
		"supported_languages": ["zh","en"],
		"default_language": "zh",
		"auto_detect": true,
		"home_slugs": {"zh":"home-zh","en":"home-en"}
	}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	resp := parseResp(t, rec)
	if int(resp["code"].(float64)) != 0 {
		t.Fatalf("expected biz code 0, got %v", resp["code"])
	}
}

func ptr(s string) *string { return &s }

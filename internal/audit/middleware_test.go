package audit

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"cms/pkg/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newAuditSvc(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.AutoMigrate(&AuditLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewService(db), db
}

func TestAuditMiddleware_LogsMutation(t *testing.T) {
	svc, db := newAuditSvc(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	admin := r.Group("/api/v1/admin")
	admin.Use(func(c *gin.Context) { c.Set(middleware.CtxKeyUserID, uint64(7)); c.Next() })
	admin.Use(svc.Middleware())
	admin.PUT("/users/:id/status", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })
	admin.GET("/users", func(c *gin.Context) { c.JSON(200, gin.H{"ok": true}) })

	// GET must NOT be audited
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/admin/users", nil))
	// PUT must be audited
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPut, "/api/v1/admin/users/42/status", nil))

	var logs []AuditLog
	db.Find(&logs)
	if len(logs) != 1 {
		t.Fatalf("expected 1 audit row (PUT only), got %d", len(logs))
	}
	e := logs[0]
	if e.OperatorID == nil || *e.OperatorID != 7 {
		t.Fatalf("operator not recorded: %+v", e.OperatorID)
	}
	if e.ResourceType != "users" || e.ResourceID != "42" {
		t.Fatalf("resource wrong: type=%q id=%q", e.ResourceType, e.ResourceID)
	}
	if e.Action != "PUT /api/v1/admin/users/:id/status" {
		t.Fatalf("action wrong: %q", e.Action)
	}
}

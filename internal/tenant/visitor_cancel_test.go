package tenant

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cms/internal/plangate"
	"cms/pkg/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupVisitorSub(t *testing.T) (*gorm.DB, *plangate.VisitorSubscription) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&plangate.VisitorSubscription{}); err != nil {
		t.Fatal(err)
	}
	exp := time.Now().Add(24 * time.Hour)
	sub := &plangate.VisitorSubscription{TenantID: 1, UserID: 9, PlanID: 5, Status: "active", StartedAt: time.Now(), ExpiresAt: &exp}
	if err := db.Create(sub).Error; err != nil {
		t.Fatal(err)
	}
	return db, sub
}

func callVisitorRoute(t *testing.T, db *gorm.DB, method, route, path string, handler gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Handle(method, route, func(c *gin.Context) {
		c.Set(middleware.CtxKeyUserID, uint64(9))
		handler(c)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, path, nil))
	return w
}

func TestVisitorCancelAtPeriodEnd_AndResume(t *testing.T) {
	db, sub := setupVisitorSub(t)
	h := &Handler{db: db}

	if w := callVisitorRoute(t, db, http.MethodPost, "/my-subscriptions/:id/cancel", "/my-subscriptions/1/cancel", h.VisitorCancelSubscription); w.Code != http.StatusOK {
		t.Fatalf("cancel code = %d, body=%s", w.Code, w.Body.String())
	}
	var got plangate.VisitorSubscription
	db.First(&got, sub.ID)
	if got.Status != "active" || !got.CancelAtPeriodEnd {
		t.Fatalf("after cancel status=%q flag=%v, want active + flag", got.Status, got.CancelAtPeriodEnd)
	}

	if w := callVisitorRoute(t, db, http.MethodPost, "/my-subscriptions/:id/resume", "/my-subscriptions/1/resume", h.VisitorResumeSubscription); w.Code != http.StatusOK {
		t.Fatalf("resume code = %d, body=%s", w.Code, w.Body.String())
	}
	db.First(&got, sub.ID)
	if got.CancelAtPeriodEnd {
		t.Fatal("resume should clear cancel_at_period_end")
	}
}

func TestVisitorSetAutoRenew(t *testing.T) {
	db, sub := setupVisitorSub(t)
	h := &Handler{db: db}
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/my-subscriptions/:id/auto-renew", func(c *gin.Context) {
		c.Set(middleware.CtxKeyUserID, uint64(9))
		h.VisitorSetAutoRenew(c)
	})
	body := `{"enabled":true}`
	req := httptest.NewRequest(http.MethodPost, "/my-subscriptions/1/auto-renew", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", w.Code, w.Body.String())
	}
	var got plangate.VisitorSubscription
	db.First(&got, sub.ID)
	if !got.AutoRenew {
		t.Fatal("auto_renew should be enabled")
	}
}

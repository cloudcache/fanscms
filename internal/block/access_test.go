package block

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"cms/pkg/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func serveMarkdown(t *testing.T, db *gorm.DB, route string, tenantID, userID uint64, role string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	svc := NewMarkdownService(db, t.TempDir(), nil)
	h := NewMarkdownHandler(svc, nil, nil)
	r := gin.New()
	r.GET(route, func(c *gin.Context) {
		c.Set("tenant_id", tenantID)
		if userID > 0 {
			c.Set(middleware.CtxKeyUserID, userID)
			c.Set(middleware.CtxKeyRole, role)
		}
		if route == "/admin/contents/:id/markdown" {
			h.GetMarkdown(c)
			return
		}
		h.GetPublicMarkdown(c)
	})
	w := httptest.NewRecorder()
	path := "/contents/post/markdown"
	if route == "/admin/contents/:id/markdown" {
		path = "/admin/contents/1/markdown"
	}
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestPublicMarkdown_PageVisibilityEnforced(t *testing.T) {
	cases := []struct {
		name       string
		visibility string
		scheduled  string
		expired    string
		wantCode   int
	}{
		{"hidden", "hidden", "", "", http.StatusNotFound},
		{"scheduled future", "public", "2999-01-01 00:00:00", "", http.StatusNotFound},
		{"expired", "public", "", "2000-01-01 00:00:00", http.StatusNotFound},
		{"login required anon", "login_required", "", "", http.StatusForbidden},
		{"purchased anon", "purchased", "", "", http.StatusForbidden},
		{"subscribed anon", "subscribed", "", "", http.StatusForbidden},
		{"public", "public", "", "", http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := setupMarkdownDB(t)
			var sched, exp interface{}
			if tc.scheduled != "" {
				sched = tc.scheduled
			}
			if tc.expired != "" {
				exp = tc.expired
			}
			db.Exec(`INSERT INTO contents (id, slug, status, tenant_id, visibility, scheduled_at, expired_at) VALUES (1, 'post', 'published', 1, ?, ?, ?)`,
				tc.visibility, sched, exp)
			if w := serveMarkdown(t, db, "/contents/:slug/markdown", 1, 0, ""); w.Code != tc.wantCode {
				t.Fatalf("code = %d, want %d (body=%s)", w.Code, tc.wantCode, w.Body.String())
			}
		})
	}
}

func TestPublicMarkdown_GrantsWithSubscriptionOrPurchase(t *testing.T) {
	db := setupMarkdownDB(t)
	db.Exec(`INSERT INTO contents (id, slug, status, tenant_id, visibility) VALUES (1, 'post', 'published', 1, 'subscribed')`)
	db.Exec(`INSERT INTO visitor_subscriptions (user_id, tenant_id, status, expires_at) VALUES (7, 1, 'active', '2999-01-01 00:00:00')`)
	if w := serveMarkdown(t, db, "/contents/:slug/markdown", 1, 7, ""); w.Code != http.StatusOK {
		t.Fatalf("subscriber code = %d, want 200", w.Code)
	}

	db.Exec(`INSERT INTO contents (id, slug, status, tenant_id, visibility) VALUES (2, 'post2', 'published', 2, 'purchased')`)
	db.Exec(`INSERT INTO content_purchases (user_id, content_id, status) VALUES (7, 2, 'completed')`)
	gin.SetMode(gin.TestMode)
	svc := NewMarkdownService(db, t.TempDir(), nil)
	h := NewMarkdownHandler(svc, nil, nil)
	r := gin.New()
	r.GET("/contents/:slug/markdown", func(c *gin.Context) {
		c.Set("tenant_id", uint64(2))
		c.Set(middleware.CtxKeyUserID, uint64(7))
		h.GetPublicMarkdown(c)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/contents/post2/markdown", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("purchaser code = %d, want 200 (body=%s)", w.Code, w.Body.String())
	}
}

func TestAdminMarkdown_RejectsCrossTenantCreator(t *testing.T) {
	db := setupMarkdownDB(t)
	db.Exec(`INSERT INTO contents (id, slug, status, tenant_id, author_id) VALUES (1, 'post', 'published', 2, 9)`)
	db.Exec(`INSERT INTO tenants (id, creator_id) VALUES (2, 8)`)

	// Creator 5 owns no part of tenant 2 → forbidden.
	if w := serveMarkdown(t, db, "/admin/contents/:id/markdown", 0, 5, "creator"); w.Code != http.StatusForbidden {
		t.Fatalf("cross-tenant creator code = %d, want 403", w.Code)
	}
	// Author of the content → allowed.
	if w := serveMarkdown(t, db, "/admin/contents/:id/markdown", 0, 9, "author"); w.Code != http.StatusOK {
		t.Fatalf("author code = %d, want 200", w.Code)
	}
	// Platform admin → allowed.
	if w := serveMarkdown(t, db, "/admin/contents/:id/markdown", 0, 1, "admin"); w.Code != http.StatusOK {
		t.Fatalf("admin code = %d, want 200", w.Code)
	}
}

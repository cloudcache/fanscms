package block

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupMarkdownDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	// The read path filters on columns not present on block.Content; create the
	// real-shaped table directly.
	stmts := []string{
		`CREATE TABLE contents (
			id INTEGER PRIMARY KEY, uuid TEXT, title TEXT, slug TEXT,
			block_file_path TEXT, content_hash TEXT, version INTEGER DEFAULT 1,
			tenant_id INTEGER DEFAULT 0, author_id INTEGER DEFAULT 0,
			status TEXT, visibility TEXT DEFAULT 'public',
			access_policy TEXT, pricing_rule TEXT,
			scheduled_at DATETIME, expired_at DATETIME, deleted_at DATETIME
		)`,
		`CREATE TABLE visitor_subscriptions (
			id INTEGER PRIMARY KEY, user_id INTEGER, tenant_id INTEGER, plan_id INTEGER, status TEXT, expires_at DATETIME
		)`,
		`CREATE TABLE visitor_plans (
			id INTEGER PRIMARY KEY, tenant_id INTEGER, slug TEXT, tier_level INTEGER, status TEXT
		)`,
		`CREATE TABLE content_purchases (
			id INTEGER PRIMARY KEY, user_id INTEGER, content_id INTEGER, status TEXT
		)`,
		`CREATE TABLE subscriptions (
			id INTEGER PRIMARY KEY, user_id INTEGER, status TEXT, expires_at DATETIME
		)`,
		`CREATE TABLE tenants (id INTEGER PRIMARY KEY, creator_id INTEGER, deleted_at DATETIME)`,
		`CREATE TABLE tenant_members (
			id INTEGER PRIMARY KEY, tenant_id INTEGER, user_id INTEGER, role TEXT, status TEXT
		)`,
	}
	for _, stmt := range stmts {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("create table: %v", err)
		}
	}
	return db
}

func postMarkdown(t *testing.T, db *gorm.DB, tenantID uint64) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	svc := NewMarkdownService(db, t.TempDir(), nil)
	h := NewMarkdownHandler(svc, nil, nil)
	r := gin.New()
	r.GET("/contents/:slug/markdown", func(c *gin.Context) {
		c.Set("tenant_id", tenantID)
		h.GetPublicMarkdown(c)
	})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/contents/post/markdown", nil)
	r.ServeHTTP(w, req)
	return w
}

func TestGetPublicMarkdown_HidesDraft(t *testing.T) {
	db := setupMarkdownDB(t)
	db.Exec(`INSERT INTO contents (id, slug, status, tenant_id) VALUES (1, 'post', 'draft', 1)`)

	if w := postMarkdown(t, db, 1); w.Code != http.StatusNotFound {
		t.Fatalf("draft status = %d, want 404", w.Code)
	}
}

func TestGetPublicMarkdown_ScopesTenant(t *testing.T) {
	db := setupMarkdownDB(t)
	db.Exec(`INSERT INTO contents (id, slug, status, tenant_id) VALUES (1, 'post', 'published', 2)`)

	// Request under tenant 1 must not see tenant 2's same-slug content.
	if w := postMarkdown(t, db, 1); w.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant status = %d, want 404", w.Code)
	}
	// Same tenant resolves it.
	if w := postMarkdown(t, db, 2); w.Code != http.StatusOK {
		t.Fatalf("own-tenant status = %d, want 200", w.Code)
	}
}

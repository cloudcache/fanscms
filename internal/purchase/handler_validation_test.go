package purchase

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"cms/pkg/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupPurchaseDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE tenants (id INTEGER PRIMARY KEY, slug TEXT, creator_id INTEGER, deleted_at DATETIME)`,
		`CREATE TABLE contents (id INTEGER PRIMARY KEY, uuid TEXT, tenant_id INTEGER, status TEXT, visibility TEXT,
			single_price INTEGER, single_currency TEXT, scheduled_at DATETIME, expired_at DATETIME, deleted_at DATETIME)`,
		`CREATE TABLE content_purchases (id INTEGER PRIMARY KEY AUTOINCREMENT, tenant_id INTEGER, content_id INTEGER,
			user_id INTEGER, amount INTEGER, currency TEXT, status TEXT, order_id INTEGER, purchased_at DATETIME, created_at DATETIME)`,
		`CREATE TABLE orders (id INTEGER PRIMARY KEY AUTOINCREMENT, order_no TEXT, user_id INTEGER, product_id INTEGER,
			tenant_id INTEGER, amount INTEGER, currency TEXT, status TEXT, payment_channel TEXT, source TEXT, extra TEXT,
			created_at DATETIME, updated_at DATETIME)`,
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("schema: %v", err)
		}
	}
	db.Exec(`INSERT INTO tenants (id, slug, creator_id) VALUES (1, 'alice', 8)`)
	return db
}

func purchaseStatus(t *testing.T, db *gorm.DB) int {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := NewHandler(db)
	r := gin.New()
	r.POST("/site/:slug/content/:content_id/purchase", func(c *gin.Context) {
		c.Set(middleware.CtxKeyUserID, uint64(9))
		h.Purchase(c)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/site/alice/content/1/purchase", nil))
	return w.Code
}

func TestPurchase_RejectsInvisibleContent(t *testing.T) {
	cases := []struct{ name, status, visibility string }{
		{"draft", "draft", "purchased"},
		{"hidden", "published", "hidden"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := setupPurchaseDB(t)
			db.Exec(`INSERT INTO contents (id, uuid, tenant_id, status, visibility, single_price, single_currency)
				VALUES (1, 'u1', 1, ?, ?, 1000, 'CNY')`, tc.status, tc.visibility)
			if code := purchaseStatus(t, db); code != http.StatusNotFound {
				t.Fatalf("code = %d, want 404", code)
			}
			var n int64
			db.Table("content_purchases").Count(&n)
			if n != 0 {
				t.Fatalf("no purchase row should be created, got %d", n)
			}
		})
	}
}

func TestPurchase_FailsClosedWithoutGateway(t *testing.T) {
	db := setupPurchaseDB(t)
	db.Exec(`INSERT INTO contents (id, uuid, tenant_id, status, visibility, single_price, single_currency)
		VALUES (1, 'u1', 1, 'published', 'purchased', 1000, 'CNY')`)
	if code := purchaseStatus(t, db); code != http.StatusBadRequest {
		t.Fatalf("code = %d, want 400 (gateway not configured)", code)
	}
	var n int64
	db.Table("content_purchases").Count(&n)
	if n != 0 {
		t.Fatalf("pending purchase must be rolled back, got %d", n)
	}
}

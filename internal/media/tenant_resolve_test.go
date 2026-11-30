package media

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"cms/pkg/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func setupTenantResolve(t *testing.T) *MediaHandler {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`CREATE TABLE tenants (id INTEGER PRIMARY KEY, creator_id INTEGER, deleted_at DATETIME)`)
	db.Exec(`CREATE TABLE tenant_members (id INTEGER PRIMARY KEY, tenant_id INTEGER, user_id INTEGER, role TEXT, status TEXT)`)
	db.Exec(`INSERT INTO tenants (id, creator_id) VALUES (1, 7), (2, 100)`)
	db.Exec(`INSERT INTO tenant_members (tenant_id, user_id, role, status) VALUES (2, 8, 'editor', 'active'), (2, 9, 'editor', 'revoked')`)
	return &MediaHandler{svc: &MediaService{db: db}}
}

func resolveCtx(userID uint64, role, header string) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/media", nil)
	if userID > 0 {
		c.Set(middleware.CtxKeyUserID, userID)
		c.Set(middleware.CtxKeyRole, role)
	}
	if header != "" {
		c.Request.Header.Set("X-Tenant-ID", header)
	}
	return c
}

func TestResolveTenantForWrite_ExplicitHeader(t *testing.T) {
	h := setupTenantResolve(t)
	cases := []struct {
		name   string
		userID uint64
		role   string
		header string
		wantID uint64
		wantOK bool
	}{
		{"owner", 7, "creator", "1", 1, true},
		{"active member", 8, "creator", "2", 2, true},
		{"revoked member", 9, "creator", "2", 0, false},
		{"non-member", 11, "creator", "2", 0, false},
		{"platform admin", 1, "admin", "99", 99, true},
		{"invalid header", 8, "creator", "abc", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := resolveCtx(tc.userID, tc.role, tc.header)
			got, ok := h.resolveTenantIDForWrite(c, tc.userID)
			if ok != tc.wantOK || (tc.wantOK && got != tc.wantID) {
				t.Fatalf("got (%d,%v), want (%d,%v)", got, ok, tc.wantID, tc.wantOK)
			}
		})
	}
}

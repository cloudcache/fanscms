package collab

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"cms/pkg/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newAccessDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	db.Exec(`CREATE TABLE tenants (id INTEGER PRIMARY KEY, creator_id INTEGER, deleted_at DATETIME)`)
	db.Exec(`CREATE TABLE tenant_members (id INTEGER PRIMARY KEY, tenant_id INTEGER, user_id INTEGER, role TEXT, status TEXT)`)
	// user 5 owns tenant 5
	db.Exec(`INSERT INTO tenants (id, creator_id) VALUES (5,5),(7,99)`)
	// user 10 is an active editor of tenant 7; user 11 an author; user 12 suspended
	db.Exec(`INSERT INTO tenant_members (tenant_id,user_id,role,status) VALUES (7,10,'editor','active'),(7,11,'author','active'),(7,12,'editor','suspended')`)
	return db
}

type accessResult struct {
	status     int
	tenantID   uint64
	memberRole string
	role       string // possibly overridden
	nexted     bool
}

func runAccess(db *gorm.DB, userID uint64, role, tenantHeader string) accessResult {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/creator/contents", nil)
	if tenantHeader != "" {
		c.Request.Header.Set("X-Tenant-ID", tenantHeader)
	}
	c.Set(middleware.CtxKeyUserID, userID)
	c.Set(middleware.CtxKeyRole, role)

	CreatorAccess(db)(c)

	res := accessResult{nexted: !c.IsAborted()}
	res.status = w.Code
	if res.status == 0 {
		res.status = http.StatusOK
	}
	if v, ok := c.Get("tenant_id"); ok {
		res.tenantID, _ = v.(uint64)
	}
	res.memberRole = middleware.GetMemberRole(c)
	res.role = middleware.GetRole(c)
	return res
}

func TestCreatorAccess_Owner(t *testing.T) {
	r := runAccess(newAccessDB(t), 5, "creator", "")
	if !r.nexted || r.tenantID != 5 || r.memberRole != "owner" || r.role != "creator" {
		t.Fatalf("owner: %+v", r)
	}
}

func TestCreatorAccess_EditorMember(t *testing.T) {
	r := runAccess(newAccessDB(t), 10, "member", "7")
	if !r.nexted || r.tenantID != 7 || r.memberRole != "editor" {
		t.Fatalf("editor member: %+v", r)
	}
	if r.role != "editor" {
		t.Fatalf("role should be overridden to editor, got %q", r.role)
	}
}

func TestCreatorAccess_AuthorMember(t *testing.T) {
	r := runAccess(newAccessDB(t), 11, "creator", "7") // platform creator invited as author
	if !r.nexted || r.tenantID != 7 || r.memberRole != "author" {
		t.Fatalf("author member: %+v", r)
	}
	if r.role != "author" {
		t.Fatalf("platform-creator invited as author must be downgraded to author, got %q", r.role)
	}
}

func TestCreatorAccess_SuspendedMemberDenied(t *testing.T) {
	r := runAccess(newAccessDB(t), 12, "member", "7")
	if r.status != http.StatusForbidden || r.nexted {
		t.Fatalf("suspended member should be 403: %+v", r)
	}
}

func TestCreatorAccess_NonMemberDenied(t *testing.T) {
	r := runAccess(newAccessDB(t), 10, "member", "5") // user 10 is not a member of tenant 5
	if r.status != http.StatusForbidden || r.nexted {
		t.Fatalf("non-member should be 403: %+v", r)
	}
}

func TestCreatorAccess_NoTenantNonCreatorDenied(t *testing.T) {
	r := runAccess(newAccessDB(t), 10, "member", "") // no owned, no header
	if r.status != http.StatusForbidden || r.nexted {
		t.Fatalf("member with no tenant should be 403: %+v", r)
	}
}

func TestCreatorAccess_PlatformAdminOverride(t *testing.T) {
	r := runAccess(newAccessDB(t), 50, "admin", "7") // admin, not owner/member of 7
	if !r.nexted || r.tenantID != 7 || r.memberRole != "owner" {
		t.Fatalf("platform admin override: %+v", r)
	}
	if r.role != "admin" {
		t.Fatalf("platform admin role must be preserved, got %q", r.role)
	}
}

func TestCreatorAccess_BootstrapCreatorNoTenant(t *testing.T) {
	r := runAccess(newAccessDB(t), 60, "creator", "") // creator role, no owned tenant
	if !r.nexted {
		t.Fatalf("creator bootstrap should pass: %+v", r)
	}
	if r.tenantID != 0 {
		t.Fatalf("bootstrap should carry no tenant, got %d", r.tenantID)
	}
}

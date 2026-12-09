package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func activeUserDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, status TEXT, role TEXT, deleted_at DATETIME)`).Error; err != nil {
		t.Fatal(err)
	}
	return db
}

func runActiveUser(db *gorm.DB, userID uint64, tokenRole string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Set(CtxKeyUserID, userID)
	c.Set(CtxKeyRole, tokenRole)
	RequireActiveUser(db)(c)
	return c, w
}

func TestRequireActiveUserReflectsDBRoleAndStatus(t *testing.T) {
	db := activeUserDB(t)
	db.Exec(`INSERT INTO users (id, status, role) VALUES (1, 'active', 'creator'), (2, 'banned', 'admin')`)

	c, w := runActiveUser(db, 1, "member")
	if w.Code != http.StatusOK {
		t.Fatalf("active user status = %d, want 200", w.Code)
	}
	if got := GetRole(c); got != "creator" {
		t.Fatalf("role = %q, want current DB role creator", got)
	}

	_, w = runActiveUser(db, 2, "admin")
	if w.Code != http.StatusForbidden {
		t.Fatalf("banned user status = %d, want 403", w.Code)
	}

	_, w = runActiveUser(db, 999, "member")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("missing user status = %d, want 401", w.Code)
	}
}

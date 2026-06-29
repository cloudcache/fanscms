package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func seedAdminCaps() {
	adminCapMu.Lock()
	adminCaps = map[string]map[string]bool{
		"finance": {
			"admin.action.finance.read":      true,
			"admin.action.withdrawal.review": true,
		},
		"editor": {
			"admin.action.content.moderate": true,
		},
	}
	adminCapMu.Unlock()
}

func runWithRole(role, code string) int {
	seedAdminCaps()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	if role != "" {
		c.Set(CtxKeyRole, role)
	}
	RequireAdminCapability(code)(c)
	return w.Code
}

func TestRequireAdminCapability(t *testing.T) {
	cases := []struct {
		name string
		role string
		code string
		want int
	}{
		{"finance can read money", "finance", "admin.action.finance.read", http.StatusOK},
		{"finance can review withdrawal", "finance", "admin.action.withdrawal.review", http.StatusOK},
		{"finance cannot moderate content", "finance", "admin.action.content.moderate", http.StatusForbidden},
		{"editor can moderate content", "editor", "admin.action.content.moderate", http.StatusOK},
		{"editor cannot read money", "editor", "admin.action.finance.read", http.StatusForbidden},
		{"admin auto-passes finance", "admin", "admin.action.finance.read", http.StatusOK},
		{"admin auto-passes content", "admin", "admin.action.content.moderate", http.StatusOK},
		{"super_admin auto-passes", "super_admin", "admin.action.withdrawal.review", http.StatusOK},
		{"member denied", "member", "admin.action.finance.read", http.StatusForbidden},
		{"no role denied", "", "admin.action.finance.read", http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// 200 path leaves recorder at default (200); Forbidden sets 403.
			got := runWithRole(tc.role, tc.code)
			if got == 0 {
				got = http.StatusOK
			}
			if got != tc.want {
				t.Fatalf("role=%s code=%s: got %d, want %d", tc.role, tc.code, got, tc.want)
			}
		})
	}
}

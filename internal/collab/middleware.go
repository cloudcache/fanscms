package collab

import (
	"strconv"

	"cms/internal/tenant"
	"cms/pkg/middleware"
	"cms/pkg/response"
	"cms/pkg/tenantctx"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// CreatorAccess gates the /creator route group and resolves the ACTIVE tenant +
// the caller's per-tenant role. It replaces a plain RequireCreator so that
// collaborators (tenant_members) can act on sites they don't own. (report 11 §B)
//
// Resolution:
//   - No X-Tenant-ID (or it equals the owned tenant): act as OWNER of the owned
//     tenant. Platform role is left untouched.
//   - X-Tenant-ID of another tenant: require an ACTIVE membership. The request's
//     role is OVERRIDDEN to the member role (admin/editor/author) so every
//     downstream role & capability check uses the per-tenant authority — this is
//     what prevents a platform-"creator" collaborator from escalating to the host
//     tenant's creator capabilities. A platform admin may override without a
//     membership.
//   - Otherwise: platform creator+ roles pass through for bootstrap (no tenant
//     context); everyone else is denied.
//
// Cross-tenant safety is additionally enforced downstream: creator content
// handlers fetch via GetByUUIDForTenant(active tenant), so a member can never
// reach another tenant's content by UUID.
func CreatorAccess(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid, ok := middleware.GetUserID(c)
		if !ok {
			response.Unauthorized(c, "未认证")
			c.Abort()
			return
		}
		role := middleware.GetRole(c)
		isPlatformAdmin := middleware.HasMinRole(role, "admin")

		var owned uint64
		db.Raw("SELECT id FROM tenants WHERE creator_id = ? AND deleted_at IS NULL LIMIT 1", uid).Scan(&owned)

		var requested uint64
		if v := c.GetHeader("X-Tenant-ID"); v != "" {
			requested, _ = strconv.ParseUint(v, 10, 64)
		}

		var tid uint64
		var memberRole string

		switch {
		case requested > 0 && requested != owned:
			var mrole string
			db.Raw("SELECT role FROM tenant_members WHERE tenant_id = ? AND user_id = ? AND status = 'active' LIMIT 1",
				requested, uid).Scan(&mrole)
			switch {
			case mrole != "":
				tid, memberRole = requested, mrole
				// Act with the per-tenant role: capability/role checks downstream
				// now reflect the membership, not the platform role.
				c.Set(middleware.CtxKeyRole, mrole)
			case isPlatformAdmin:
				tid, memberRole = requested, "owner" // platform admin override, keeps real role
			default:
				response.Forbidden(c, "无权访问该站点")
				c.Abort()
				return
			}
		case owned > 0:
			tid, memberRole = owned, "owner"
		default:
			// No owned tenant and no valid membership. Members/creators must create a
			// site first (POST /users/me/become-creator). Platform admins may pass
			// through without a tenant for cross-tenant admin tooling.
			if !isPlatformAdmin {
				response.Forbidden(c, "请先开通创作者站点")
				c.Abort()
				return
			}
			c.Next()
			return
		}

		c.Set(tenant.ContextKeyTenantID, tid)
		c.Set(middleware.CtxKeyMemberRole, memberRole)
		c.Request = c.Request.WithContext(tenantctx.With(c.Request.Context(), tid))
		c.Next()
	}
}

// Package collab implements tenant collaborators: a user can join other
// creators' tenants as admin / editor / author, via email invites that support
// unregistered users. See docs/reviews/11-rbac-collab-curation-design.md §B.
package collab

import "time"

// Member roles within a tenant.
const (
	RoleAdmin  = "admin"  // manage content + members + settings (not billing/ownership)
	RoleEditor = "editor" // edit/publish any content in the tenant
	RoleAuthor = "author" // manage only own content
)

// Member statuses.
const (
	StatusActive    = "active"
	StatusSuspended = "suspended"
	StatusRevoked   = "revoked"
)

// Invite statuses.
const (
	InvitePending  = "pending"
	InviteAccepted = "accepted"
	InviteRevoked  = "revoked"
	InviteExpired  = "expired"
)

// TenantMember records an accepted collaborator membership.
type TenantMember struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID  uint64    `gorm:"uniqueIndex:uk_tenant_user,priority:1;index" json:"tenant_id"`
	UserID    uint64    `gorm:"uniqueIndex:uk_tenant_user,priority:2;index" json:"user_id"`
	Role      string    `gorm:"type:varchar(16);default:author" json:"role"`
	Status    string    `gorm:"type:varchar(16);default:active" json:"status"`
	InvitedBy uint64    `json:"invited_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Transient display fields (populated by joins for the team UI).
	Username string `gorm:"->" json:"username,omitempty"`
	Email    string `gorm:"->" json:"email,omitempty"`
}

// TableName pins the table.
func (TenantMember) TableName() string { return "tenant_members" }

// TenantMemberInvite is a pending email invitation (unregistered-user friendly).
type TenantMemberInvite struct {
	ID         uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID   uint64     `gorm:"index" json:"tenant_id"`
	Email      string     `gorm:"type:varchar(255);index" json:"email"`
	Role       string     `gorm:"type:varchar(16);default:author" json:"role"`
	Token      string     `gorm:"type:varchar(64);uniqueIndex" json:"-"`
	Status     string     `gorm:"type:varchar(16);default:pending" json:"status"`
	ExpiresAt  time.Time  `json:"expires_at"`
	AcceptedAt *time.Time `json:"accepted_at,omitempty"`
	AcceptedBy *uint64    `json:"accepted_by,omitempty"`
	InvitedBy  uint64     `json:"invited_by"`
	CreatedAt  time.Time  `json:"created_at"`
}

// TableName pins the table.
func (TenantMemberInvite) TableName() string { return "tenant_member_invites" }

// InviteRequest is the create-invite body.
type InviteRequest struct {
	Email string `json:"email" binding:"required,email"`
	Role  string `json:"role" binding:"required"`
}

// UpdateRoleRequest changes a member's role.
type UpdateRoleRequest struct {
	Role string `json:"role" binding:"required"`
}

// AcceptRequest is the accept-invite body.
type AcceptRequest struct {
	Token string `json:"token" binding:"required"`
}

// TenantRef is a lightweight tenant descriptor for the "my tenants" switcher.
type TenantRef struct {
	TenantID uint64 `json:"tenant_id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Role     string `json:"role"` // "owner" or member role
}

// ValidRole reports whether r is an assignable member role.
func ValidRole(r string) bool {
	return r == RoleAdmin || r == RoleEditor || r == RoleAuthor
}

package collab

import (
	"time"

	"gorm.io/gorm"
)

// Repository handles data access for collaborators.
type Repository struct {
	db *gorm.DB
}

// NewRepository creates a new collab Repository.
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// --- members ---

// ListMembers returns active+suspended members of a tenant with user display info.
func (r *Repository) ListMembers(tenantID uint64) ([]TenantMember, error) {
	var out []TenantMember
	err := r.db.Table("tenant_members AS m").
		Select("m.*, u.username AS username, u.email AS email").
		Joins("LEFT JOIN users u ON u.id = m.user_id").
		Where("m.tenant_id = ? AND m.status <> ?", tenantID, StatusRevoked).
		Order("m.created_at").
		Scan(&out).Error
	return out, err
}

// FindMembership returns the active membership of a user in a tenant, or nil.
func (r *Repository) FindMembership(tenantID, userID uint64) (*TenantMember, error) {
	var m TenantMember
	err := r.db.Where("tenant_id = ? AND user_id = ? AND status = ?", tenantID, userID, StatusActive).
		First(&m).Error
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// CountMembers counts non-revoked members + pending invites for the collaborators quota.
func (r *Repository) CountMembers(tenantID uint64) (int64, error) {
	var members, invites int64
	if err := r.db.Table("tenant_members").
		Where("tenant_id = ? AND status <> ?", tenantID, StatusRevoked).
		Count(&members).Error; err != nil {
		return 0, err
	}
	if err := r.db.Table("tenant_member_invites").
		Where("tenant_id = ? AND status = ?", tenantID, InvitePending).
		Count(&invites).Error; err != nil {
		return 0, err
	}
	return members + invites, nil
}

// UpsertMember creates or reactivates a membership.
func (r *Repository) UpsertMember(m *TenantMember) error {
	return r.db.Where("tenant_id = ? AND user_id = ?", m.TenantID, m.UserID).
		Assign(map[string]interface{}{"role": m.Role, "status": StatusActive, "invited_by": m.InvitedBy}).
		FirstOrCreate(m).Error
}

// UpdateMemberRole sets a member's role.
func (r *Repository) UpdateMemberRole(tenantID, memberID uint64, role string) error {
	return r.db.Table("tenant_members").
		Where("id = ? AND tenant_id = ?", memberID, tenantID).
		Update("role", role).Error
}

// RevokeMember marks a member revoked.
func (r *Repository) RevokeMember(tenantID, memberID uint64) error {
	return r.db.Table("tenant_members").
		Where("id = ? AND tenant_id = ?", memberID, tenantID).
		Update("status", StatusRevoked).Error
}

// OwnedTenantRef returns the user's own site as a TenantRef (role="owner"), or nil.
func (r *Repository) OwnedTenantRef(userID uint64) (*TenantRef, error) {
	var ref TenantRef
	err := r.db.Table("tenants").
		Select("id AS tenant_id, slug, name").
		Where("creator_id = ? AND deleted_at IS NULL", userID).
		Take(&ref).Error
	if err != nil {
		return nil, err
	}
	ref.Role = "owner"
	return &ref, nil
}

// ListTenantsForUser returns tenants the user collaborates on (active memberships).
func (r *Repository) ListTenantsForUser(userID uint64) ([]TenantRef, error) {
	var out []TenantRef
	err := r.db.Table("tenant_members AS m").
		Select("m.tenant_id AS tenant_id, t.slug AS slug, t.name AS name, m.role AS role").
		Joins("JOIN tenants t ON t.id = m.tenant_id AND t.deleted_at IS NULL").
		Where("m.user_id = ? AND m.status = ?", userID, StatusActive).
		Scan(&out).Error
	return out, err
}

// --- invites ---

// CreateInvite inserts a pending invite.
func (r *Repository) CreateInvite(inv *TenantMemberInvite) error {
	return r.db.Create(inv).Error
}

// PendingInviteForEmail returns a pending invite for (tenant, email), or nil.
func (r *Repository) PendingInviteForEmail(tenantID uint64, email string) (*TenantMemberInvite, error) {
	var inv TenantMemberInvite
	err := r.db.Where("tenant_id = ? AND email = ? AND status = ?", tenantID, email, InvitePending).
		First(&inv).Error
	if err != nil {
		return nil, err
	}
	return &inv, nil
}

// FindInviteByToken returns an invite by its token.
func (r *Repository) FindInviteByToken(token string) (*TenantMemberInvite, error) {
	var inv TenantMemberInvite
	if err := r.db.Where("token = ?", token).First(&inv).Error; err != nil {
		return nil, err
	}
	return &inv, nil
}

// ListPendingInvites returns pending invites of a tenant.
func (r *Repository) ListPendingInvites(tenantID uint64) ([]TenantMemberInvite, error) {
	var out []TenantMemberInvite
	err := r.db.Where("tenant_id = ? AND status = ?", tenantID, InvitePending).
		Order("created_at DESC").Find(&out).Error
	return out, err
}

// MarkInviteAccepted flags an invite accepted by a user.
func (r *Repository) MarkInviteAccepted(id, userID uint64, at time.Time) error {
	return r.db.Table("tenant_member_invites").
		Where("id = ?", id).
		Updates(map[string]interface{}{"status": InviteAccepted, "accepted_at": at, "accepted_by": userID}).Error
}

// RevokeInvite marks an invite revoked.
func (r *Repository) RevokeInvite(tenantID, inviteID uint64) error {
	return r.db.Table("tenant_member_invites").
		Where("id = ? AND tenant_id = ?", inviteID, tenantID).
		Update("status", InviteRevoked).Error
}

// UserEmail returns a user's email by id.
func (r *Repository) UserEmail(userID uint64) (string, error) {
	var email string
	err := r.db.Table("users").Select("email").Where("id = ?", userID).Take(&email).Error
	return email, err
}

// OwnsTenant reports whether the user is the owner (creator) of the tenant.
func (r *Repository) OwnsTenant(tenantID, userID uint64) (bool, error) {
	var n int64
	err := r.db.Table("tenants").
		Where("id = ? AND creator_id = ? AND deleted_at IS NULL", tenantID, userID).
		Count(&n).Error
	return n > 0, err
}

// TenantNameSlug returns a tenant's name and slug (for invite display).
func (r *Repository) TenantNameSlug(tenantID uint64) (name, slug string, err error) {
	var row struct{ Name, Slug string }
	err = r.db.Table("tenants").Select("name, slug").Where("id = ?", tenantID).Take(&row).Error
	return row.Name, row.Slug, err
}

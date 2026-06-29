package collab

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"strings"
	"time"

	"gorm.io/gorm"
)

// quotaFunc reports whether a tenant may add another collaborator. main.go passes
// a closure backed by plangate.Gate (kept as a func to avoid an import cycle).
type quotaFunc func(ctx context.Context, tenantID uint64) (bool, error)

// Mailer delivers invite emails. Unset → logging fallback.
type Mailer interface {
	SendCollabInvite(ctx context.Context, toEmail, acceptURL, siteName string) error
}

type logMailer struct{}

func (logMailer) SendCollabInvite(_ context.Context, toEmail, acceptURL, siteName string) error {
	log.Printf("[collab] invite for %s to join %q: %s", toEmail, siteName, acceptURL)
	return nil
}

// Service holds collaborator business logic.
type Service struct {
	repo     *Repository
	canQuota quotaFunc
	mailer   Mailer
	baseURL  string // frontend base for the accept link
}

const defaultInviteTTL = 14 * 24 * time.Hour

func nowUTC() time.Time { return time.Now().UTC() }

var (
	errBadRole     = errors.New("无效的成员角色")
	errQuota       = errors.New("协作者数量已达套餐上限")
	errInviteState = errors.New("邀请无效或已过期")
	errEmailMismat = errors.New("当前账号邮箱与邀请邮箱不一致")
)

// NewService builds a collaborator service. quota may be nil (no quota enforcement).
func NewService(repo *Repository, quota quotaFunc, mailer Mailer, baseURL string) *Service {
	if mailer == nil {
		mailer = logMailer{}
	}
	return &Service{repo: repo, canQuota: quota, mailer: mailer, baseURL: strings.TrimRight(baseURL, "/")}
}

func genToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ListMembers returns members of a tenant.
func (s *Service) ListMembers(tenantID uint64) ([]TenantMember, error) {
	return s.repo.ListMembers(tenantID)
}

// ListPendingInvites returns pending invites of a tenant.
func (s *Service) ListPendingInvites(tenantID uint64) ([]TenantMemberInvite, error) {
	return s.repo.ListPendingInvites(tenantID)
}

// Invite creates (or returns existing) a pending invite and sends the email.
func (s *Service) Invite(ctx context.Context, tenantID, invitedBy uint64, email, role string) (*TenantMemberInvite, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if !ValidRole(role) {
		return nil, errBadRole
	}
	if s.canQuota != nil {
		ok, err := s.canQuota(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, errQuota
		}
	}
	// Idempotent: reuse a pending invite for the same email.
	if existing, err := s.repo.PendingInviteForEmail(tenantID, email); err == nil && existing != nil {
		return existing, nil
	}
	token, err := genToken()
	if err != nil {
		return nil, err
	}
	inv := &TenantMemberInvite{
		TenantID:  tenantID,
		Email:     email,
		Role:      role,
		Token:     token,
		Status:    InvitePending,
		ExpiresAt: nowUTC().Add(defaultInviteTTL),
		InvitedBy: invitedBy,
	}
	if err := s.repo.CreateInvite(inv); err != nil {
		return nil, err
	}
	name, _, _ := s.repo.TenantNameSlug(tenantID)
	_ = s.mailer.SendCollabInvite(ctx, email, s.baseURL+"/invite/accept?token="+token, name)
	return inv, nil
}

// InviteInfo is the public view of an invite (for the accept page).
type InviteInfo struct {
	SiteName string `json:"site_name"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	Valid    bool   `json:"valid"`
}

// GetInvite validates a token and returns display info.
func (s *Service) GetInvite(token string) (*InviteInfo, error) {
	inv, err := s.repo.FindInviteByToken(token)
	if err != nil {
		return nil, errInviteState
	}
	valid := inv.Status == InvitePending && inv.ExpiresAt.After(nowUTC())
	name, _, _ := s.repo.TenantNameSlug(inv.TenantID)
	return &InviteInfo{SiteName: name, Email: inv.Email, Role: inv.Role, Valid: valid}, nil
}

// Accept turns a valid invite into an active membership for the given user.
// userEmail must match the invite email (prevents token theft / hijack).
func (s *Service) Accept(ctx context.Context, token string, userID uint64, userEmail string) (*TenantMember, error) {
	inv, err := s.repo.FindInviteByToken(token)
	if err != nil {
		return nil, errInviteState
	}
	if inv.Status != InvitePending || inv.ExpiresAt.Before(nowUTC()) {
		return nil, errInviteState
	}
	if !strings.EqualFold(strings.TrimSpace(userEmail), inv.Email) {
		return nil, errEmailMismat
	}
	m := &TenantMember{
		TenantID:  inv.TenantID,
		UserID:    userID,
		Role:      inv.Role,
		Status:    StatusActive,
		InvitedBy: inv.InvitedBy,
	}
	if err := s.repo.UpsertMember(m); err != nil {
		return nil, err
	}
	if err := s.repo.MarkInviteAccepted(inv.ID, userID, nowUTC()); err != nil {
		return nil, err
	}
	return m, nil
}

// UpdateRole changes a member's role.
func (s *Service) UpdateRole(tenantID, memberID uint64, role string) error {
	if !ValidRole(role) {
		return errBadRole
	}
	return s.repo.UpdateMemberRole(tenantID, memberID, role)
}

// Remove revokes a membership.
func (s *Service) Remove(tenantID, memberID uint64) error {
	return s.repo.RevokeMember(tenantID, memberID)
}

// RevokeInvite cancels a pending invite.
func (s *Service) RevokeInvite(tenantID, inviteID uint64) error {
	return s.repo.RevokeInvite(tenantID, inviteID)
}

// Membership returns a user's active membership in a tenant (nil if none).
func (s *Service) Membership(tenantID, userID uint64) (*TenantMember, error) {
	m, err := s.repo.FindMembership(tenantID, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return m, err
}

// MyTenants lists every site the user can act on: their own (role="owner", first)
// plus the sites they collaborate on.
func (s *Service) MyTenants(userID uint64) ([]TenantRef, error) {
	refs, err := s.repo.ListTenantsForUser(userID)
	if err != nil {
		return nil, err
	}
	if owned, oerr := s.repo.OwnedTenantRef(userID); oerr == nil && owned != nil {
		refs = append([]TenantRef{*owned}, refs...)
	}
	return refs, nil
}

// UserEmail returns a user's email (used to match invites on accept).
func (s *Service) UserEmail(userID uint64) (string, error) {
	return s.repo.UserEmail(userID)
}

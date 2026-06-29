package collab

import (
	"context"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newTestSvc(t *testing.T, quota quotaFunc) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.AutoMigrate(&TenantMember{}, &TenantMemberInvite{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT)`)
	db.Exec(`CREATE TABLE tenants (id INTEGER PRIMARY KEY, name TEXT, slug TEXT, creator_id INTEGER, deleted_at DATETIME)`)
	db.Exec(`INSERT INTO tenants (id,name,slug,creator_id) VALUES (1,'Acme','acme',5)`)
	db.Exec(`INSERT INTO users (id,email) VALUES (9,'bob@example.com')`)
	return NewService(NewRepository(db), quota, nil, "https://app.test"), db
}

func allowAll(context.Context, uint64) (bool, error) { return true, nil }

func TestInvite_AndAccept(t *testing.T) {
	s, _ := newTestSvc(t, allowAll)

	inv, err := s.Invite(context.Background(), 1, 5, "BOB@example.com", RoleEditor)
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	if inv.Email != "bob@example.com" || inv.Status != InvitePending {
		t.Fatalf("bad invite: %+v", inv)
	}

	// duplicate invite → idempotent (same row)
	inv2, _ := s.Invite(context.Background(), 1, 5, "bob@example.com", RoleAuthor)
	if inv2.ID != inv.ID {
		t.Fatalf("expected idempotent invite, got new id %d vs %d", inv2.ID, inv.ID)
	}

	// accept with matching email
	m, err := s.Accept(context.Background(), inv.Token, 9, "bob@example.com")
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if m.Role != RoleEditor || m.Status != StatusActive {
		t.Fatalf("bad membership: %+v", m)
	}
	// invite now accepted
	info, _ := s.GetInvite(inv.Token)
	if info.Valid {
		t.Fatalf("invite should be invalid after accept")
	}
}

func TestAccept_EmailMismatchRejected(t *testing.T) {
	s, db := newTestSvc(t, allowAll)
	inv, _ := s.Invite(context.Background(), 1, 5, "bob@example.com", RoleAuthor)
	db.Exec(`INSERT INTO users (id,email) VALUES (10,'eve@evil.com')`)
	if _, err := s.Accept(context.Background(), inv.Token, 10, "eve@evil.com"); err != errEmailMismat {
		t.Fatalf("expected email-mismatch rejection, got %v", err)
	}
}

func TestInvite_QuotaBlocks(t *testing.T) {
	deny := func(context.Context, uint64) (bool, error) { return false, nil }
	s, _ := newTestSvc(t, deny)
	if _, err := s.Invite(context.Background(), 1, 5, "bob@example.com", RoleAuthor); err != errQuota {
		t.Fatalf("expected quota error, got %v", err)
	}
}

func TestInvite_BadRole(t *testing.T) {
	s, _ := newTestSvc(t, allowAll)
	if _, err := s.Invite(context.Background(), 1, 5, "bob@example.com", "owner"); err != errBadRole {
		t.Fatalf("expected bad-role error, got %v", err)
	}
}

func TestMyTenants(t *testing.T) {
	s, _ := newTestSvc(t, allowAll)
	inv, _ := s.Invite(context.Background(), 1, 5, "bob@example.com", RoleEditor)
	_, _ = s.Accept(context.Background(), inv.Token, 9, "bob@example.com")
	refs, err := s.MyTenants(9)
	if err != nil {
		t.Fatalf("mytenants: %v", err)
	}
	if len(refs) != 1 || refs[0].Slug != "acme" || refs[0].Role != RoleEditor {
		t.Fatalf("bad refs: %+v", refs)
	}
}

package newsletter

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type fakeSender struct{ sent int }

func (f *fakeSender) Send(context.Context, string, string, string) error { f.sent++; return nil }
func (f *fakeSender) Enabled() bool                                      { return true }

func setupNewsletterDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE tenants (id INTEGER PRIMARY KEY, name TEXT, deleted_at DATETIME)`,
		`CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, uuid TEXT, username TEXT, email TEXT, display_name TEXT, password TEXT, status TEXT DEFAULT 'active', is_creator INTEGER DEFAULT 0, token_version INTEGER DEFAULT 0, deleted_at DATETIME, created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE visitor_plans (id INTEGER PRIMARY KEY AUTOINCREMENT, tenant_id INTEGER, name TEXT, slug TEXT, price INTEGER, currency TEXT DEFAULT 'CNY', billing_cycle TEXT, tier_level INTEGER DEFAULT 0, status TEXT DEFAULT 'active', created_at DATETIME, updated_at DATETIME)`,
		`CREATE TABLE visitor_subscriptions (id INTEGER PRIMARY KEY AUTOINCREMENT, tenant_id INTEGER, user_id INTEGER, plan_id INTEGER, status TEXT, source TEXT, started_at DATETIME, expires_at DATETIME, created_at DATETIME, updated_at DATETIME)`,
		`INSERT INTO tenants (id,name) VALUES (1,'Site')`,
		`INSERT INTO users (id,username,email,display_name) VALUES (1,'paid','paid@x.com','Paid'),(2,'free','free@x.com','Free'),(3,'out','out@x.com','Out'),(4,'none','none@x.com','None')`,
		`INSERT INTO visitor_plans (id,name,price,billing_cycle) VALUES (1,'Paid',1000,'monthly'),(2,'Free',0,'free')`,
		`INSERT INTO visitor_subscriptions (id,tenant_id,user_id,plan_id,status,expires_at) VALUES
			(1,1,1,1,'active',NULL),(2,1,2,2,'active',NULL),(3,1,3,1,'active',NULL)`,
	}
	for _, stmt := range stmts {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("schema: %v", err)
		}
	}
	if err := db.AutoMigrate(&MemberLabel{}, &MemberLabelAssignment{}, &MemberNewsletterPref{}, &NewsletterCampaign{}, &NewsletterDelivery{}, &MemberSegment{}); err != nil {
		t.Fatalf("migrate newsletter: %v", err)
	}
	return db
}

func audienceIDs(t *testing.T, svc *Service, typ string, labelID *uint64) map[uint64]bool {
	t.Helper()
	rec, err := svc.audience(1, typ, labelID, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[uint64]bool{}
	for _, r := range rec {
		out[r.UserID] = true
	}
	return out
}

func TestAudienceSegments(t *testing.T) {
	db := setupNewsletterDB(t)
	svc := NewService(db, &fakeSender{}, "secret", "")
	db.Exec(`INSERT INTO member_newsletter_prefs (tenant_id,user_id,opted_out) VALUES (1,3,TRUE)`)
	label, err := svc.CreateLabel(1, "VIP", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetMemberLabels(1, 1, []uint64{label.ID}); err != nil {
		t.Fatal(err)
	}

	all := audienceIDs(t, svc, "all", nil)
	if !all[1] || !all[2] || all[3] || all[4] {
		t.Fatalf("all audience = %v", all)
	}
	paid := audienceIDs(t, svc, "paid", nil)
	if !paid[1] || paid[2] {
		t.Fatalf("paid audience = %v", paid)
	}
	free := audienceIDs(t, svc, "free", nil)
	if !free[2] || free[1] {
		t.Fatalf("free audience = %v", free)
	}
	lab := audienceIDs(t, svc, "label", &label.ID)
	if !lab[1] || lab[2] {
		t.Fatalf("label audience = %v", lab)
	}
}

func TestUnsubscribeAndSend(t *testing.T) {
	db := setupNewsletterDB(t)
	sender := &fakeSender{}
	svc := NewService(db, sender, "secret", "https://site.test")

	// Unsubscribe user 2 via signed token.
	if err := svc.Unsubscribe(svc.UnsubscribeToken(1, 2)); err != nil {
		t.Fatal(err)
	}
	if err := svc.Unsubscribe(svc.UnsubscribeToken(1, 3)); err != nil {
		t.Fatal(err)
	}
	if audienceIDs(t, svc, "all", nil)[2] || audienceIDs(t, svc, "all", nil)[3] {
		t.Fatal("unsubscribed users must not be in audience")
	}

	camp, err := svc.CreateCampaign(1, 9, "Hello", "<p>hi</p>", "all", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.QueueCampaign(1, camp.ID); err != nil {
		t.Fatal(err)
	}
	n, err := svc.SendQueued(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("send n=%d err=%v", n, err)
	}
	if sender.sent != 1 {
		t.Fatalf("sender.sent = %d, want 1 (only user 1)", sender.sent)
	}
	var status string
	db.Raw(`SELECT status FROM newsletter_campaigns WHERE id=?`, camp.ID).Scan(&status)
	if status != "sent" {
		t.Fatalf("campaign status = %q", status)
	}
	// Rerun does nothing (no longer queued).
	if n, _ := svc.SendQueued(context.Background()); n != 0 {
		t.Fatalf("second send n=%d", n)
	}
}

func TestListMembersIncludesLabels(t *testing.T) {
	db := setupNewsletterDB(t)
	svc := NewService(db, &fakeSender{}, "secret", "")
	label, _ := svc.CreateLabel(1, "VIP", nil)
	svc.SetMemberLabels(1, 1, []uint64{label.ID})
	rows, total, err := svc.ListMembers(1, "", 0, 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 {
		t.Fatalf("total = %d, want 3", total)
	}
	found := false
	for _, r := range rows {
		if r.UserID == 1 && len(r.Labels) == 1 && r.Labels[0].Name == "VIP" {
			found = true
		}
	}
	if !found {
		t.Fatalf("user 1 labels missing: %+v", rows)
	}
	_ = time.Now()
}

func TestImportExportMembers(t *testing.T) {
	db := setupNewsletterDB(t)
	svc := NewService(db, &fakeSender{}, "secret", "https://site.test")
	csvBody := "email,username,display_name,labels,newsletter\n" +
		"new@example.com,newbie,Newbie,VIP;Beta,true\n" +
		"paid@x.com,paid,Paid Name,,false\n"
	summary, err := svc.ImportMembersCSV(1, strings.NewReader(csvBody))
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if summary.Created != 1 || summary.Updated != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	var newID uint64
	db.Raw(`SELECT id FROM users WHERE email='new@example.com'`).Scan(&newID)
	if newID == 0 {
		t.Fatal("new user not created")
	}
	var subCount int64
	db.Table("visitor_subscriptions").Where("tenant_id=1 AND user_id=?", newID).Count(&subCount)
	if subCount == 0 {
		t.Fatal("imported member should get a subscription")
	}
	var labelCount int64
	db.Table("member_label_assignments").Where("tenant_id=1 AND user_id=?", newID).Count(&labelCount)
	if labelCount != 2 {
		t.Fatalf("labels assigned = %d, want 2", labelCount)
	}
	var optedOut bool
	db.Raw(`SELECT opted_out FROM member_newsletter_prefs WHERE tenant_id=1 AND user_id=1`).Scan(&optedOut)
	if !optedOut {
		t.Fatal("paid@x.com should be opted out")
	}

	var buf bytes.Buffer
	if err := svc.ExportMembersCSV(1, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	records, err := csv.NewReader(bytes.NewReader(buf.Bytes())).ReadAll()
	if err != nil {
		t.Fatalf("parse export: %v", err)
	}
	found := false
	for _, rec := range records {
		if len(rec) > 0 && rec[0] == "new@example.com" {
			found = true
			if !strings.Contains(rec[6], "VIP") || !strings.Contains(rec[6], "Beta") {
				t.Fatalf("export labels = %q", rec[6])
			}
		}
	}
	if !found {
		t.Fatal("new member missing from export")
	}
}

type flakySender struct{ fails int }

func (f *flakySender) Send(context.Context, string, string, string) error {
	if f.fails > 0 {
		f.fails--
		return errors.New("temporary failure")
	}
	return nil
}
func (f *flakySender) Enabled() bool { return true }

func TestNewsletterRetriesFailedDelivery(t *testing.T) {
	db := setupNewsletterDB(t)
	sender := &flakySender{fails: 1}
	svc := NewService(db, sender, "secret", "")
	label, _ := svc.CreateLabel(1, "Only1", nil)
	svc.SetMemberLabels(1, 1, []uint64{label.ID})
	camp, err := svc.CreateCampaign(1, 9, "Hello", "<p>hi</p>", "label", &label.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.QueueCampaign(1, camp.ID); err != nil {
		t.Fatal(err)
	}
	// First run fails and requeues for retry.
	if _, err := svc.SendQueued(context.Background()); err != nil {
		t.Fatal(err)
	}
	var status string
	db.Raw(`SELECT status FROM newsletter_campaigns WHERE id=?`, camp.ID).Scan(&status)
	if status != "queued" {
		t.Fatalf("after failure status = %q, want queued", status)
	}
	// Second run succeeds.
	if _, err := svc.SendQueued(context.Background()); err != nil {
		t.Fatal(err)
	}
	db.Raw(`SELECT status FROM newsletter_campaigns WHERE id=?`, camp.ID).Scan(&status)
	if status != "sent" {
		t.Fatalf("after retry status = %q, want sent", status)
	}
	var attempts int
	db.Raw(`SELECT attempts FROM newsletter_deliveries WHERE campaign_id=? AND user_id=1`, camp.ID).Scan(&attempts)
	if attempts != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
}

func TestSegmentAudience(t *testing.T) {
	db := setupNewsletterDB(t)
	svc := NewService(db, &fakeSender{}, "secret", "")
	seg, err := svc.CreateSegment(1, "Paid users", []byte(`{"match":"all","plan_ids":[1]}`))
	if err != nil {
		t.Fatalf("create segment: %v", err)
	}
	rec, err := svc.audience(1, "segment", nil, &seg.ID)
	if err != nil {
		t.Fatalf("audience: %v", err)
	}
	ids := map[uint64]bool{}
	for _, r := range rec {
		ids[r.UserID] = true
	}
	if !ids[1] || !ids[3] || ids[2] {
		t.Fatalf("segment audience = %v, want users 1 and 3", ids)
	}
}

func TestSegmentCountPreviewUpdate(t *testing.T) {
	db := setupNewsletterDB(t)
	svc := NewService(db, &fakeSender{}, "secret", "")
	seg, err := svc.CreateSegment(1, "Paid", []byte(`{"plan_ids":[1]}`))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := svc.CountSegment(1, seg.ID); err != nil || n != 2 {
		t.Fatalf("count=%d err=%v, want 2 (users 1,3 on plan 1)", n, err)
	}
	if n, err := svc.PreviewSegment(1, `{"plan_ids":[2]}`); err != nil || n != 1 {
		t.Fatalf("preview=%d err=%v, want 1", n, err)
	}
	updated, err := svc.UpdateSegment(1, seg.ID, "Free only", []byte(`{"plan_ids":[2]}`))
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Name != "Free only" {
		t.Fatalf("name = %q", updated.Name)
	}
	if n, _ := svc.CountSegment(1, seg.ID); n != 1 {
		t.Fatalf("updated count = %d, want 1", n)
	}
}

func TestRecordOpen(t *testing.T) {
	db := setupNewsletterDB(t)
	svc := NewService(db, &fakeSender{}, "secret", "")
	d := NewsletterDelivery{CampaignID: 1, TenantID: 1, UserID: 1, Email: "a@x.com", Status: "sent"}
	if err := db.Create(&d).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.RecordOpen(d.ID, "bad-token"); err == nil {
		t.Fatal("bad token should fail")
	}
	if err := svc.RecordOpen(d.ID, svc.OpenToken(d.ID)); err != nil {
		t.Fatalf("open: %v", err)
	}
	_ = svc.RecordOpen(d.ID, svc.OpenToken(d.ID))
	var got NewsletterDelivery
	db.First(&got, d.ID)
	if got.OpenedAt == nil || got.OpenCount != 2 {
		t.Fatalf("opened_at=%v open_count=%d", got.OpenedAt, got.OpenCount)
	}
}

func TestMemberAnalytics(t *testing.T) {
	db := setupNewsletterDB(t)
	db.Exec(`UPDATE visitor_subscriptions SET source = 'gateway' WHERE tenant_id = 1`)
	db.Exec(`INSERT INTO newsletter_deliveries (campaign_id,tenant_id,user_id,email,status,attempts,sent_at)
		VALUES (1,1,1,'a@x.com','sent',1,CURRENT_TIMESTAMP),(1,1,2,'b@x.com','sent',1,CURRENT_TIMESTAMP)`)
	db.Exec(`UPDATE newsletter_deliveries SET opened_at = CURRENT_TIMESTAMP WHERE user_id = 1`)
	svc := NewService(db, &fakeSender{}, "secret", "")
	stats, err := svc.MemberAnalytics(1, 30)
	if err != nil {
		t.Fatalf("analytics: %v", err)
	}
	if stats.TotalMembers != 3 || stats.ActiveMembers != 3 {
		t.Fatalf("totals = %d/%d, want 3/3", stats.TotalMembers, stats.ActiveMembers)
	}
	if len(stats.Attribution) != 1 || stats.Attribution[0].Source != "gateway" || stats.Attribution[0].Count != 3 {
		t.Fatalf("attribution = %+v", stats.Attribution)
	}
	if stats.Newsletter.Sent != 2 || stats.Newsletter.Opened != 1 {
		t.Fatalf("newsletter = %+v", stats.Newsletter)
	}
	if stats.Newsletter.OpenRate != 0.5 {
		t.Fatalf("open rate = %v", stats.Newsletter.OpenRate)
	}
}

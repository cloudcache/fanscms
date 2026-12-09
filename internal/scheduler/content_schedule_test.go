package scheduler

import (
	"context"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newScheduleDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`CREATE TABLE contents (
		id INTEGER PRIMARY KEY, tenant_id INTEGER, status TEXT,
		scheduled_at DATETIME, expired_at DATETIME, published_at DATETIME,
		version INTEGER DEFAULT 1,
		updated_at DATETIME, deleted_at DATETIME)`)
	return db
}

func TestPublishScheduledContents(t *testing.T) {
	db := newScheduleDB(t)
	past := time.Now().Add(-time.Hour)
	future := time.Now().Add(time.Hour)
	db.Exec(`INSERT INTO contents (id,tenant_id,status,scheduled_at) VALUES (1,10,'scheduled',?),(2,20,'scheduled',?)`, past, future)

	var enqueued []uint64
	job := PublishScheduledContents(db, func(_ context.Context, tenantID uint64) error {
		enqueued = append(enqueued, tenantID)
		return nil
	})
	n, err := job(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("want 1 published, got %d err=%v", n, err)
	}
	var s1, s2 string
	db.Raw(`SELECT status FROM contents WHERE id=1`).Scan(&s1)
	db.Raw(`SELECT status FROM contents WHERE id=2`).Scan(&s2)
	if s1 != "published" || s2 != "scheduled" {
		t.Fatalf("statuses = %q %q", s1, s2)
	}
	if len(enqueued) != 1 || enqueued[0] != 10 {
		t.Fatalf("enqueued = %v, want [10]", enqueued)
	}
}

func TestPublishScheduledContents_RevertsOnEnqueueFailure(t *testing.T) {
	db := newScheduleDB(t)
	past := time.Now().Add(-time.Hour)
	db.Exec(`INSERT INTO contents (id,tenant_id,status,scheduled_at) VALUES (1,10,'scheduled',?)`, past)

	job := PublishScheduledContents(db, func(_ context.Context, tenantID uint64) error {
		return context.DeadlineExceeded
	})
	n, err := job(context.Background())
	if err == nil {
		t.Fatalf("expected enqueue error to surface")
	}
	if n != 0 {
		t.Fatalf("published count = %d, want 0 on enqueue failure", n)
	}
	var status string
	db.Raw(`SELECT status FROM contents WHERE id=1`).Scan(&status)
	if status != "scheduled" {
		t.Fatalf("status = %q, want scheduled after reverted enqueue", status)
	}
}

func TestExpirePublishedContents(t *testing.T) {
	db := newScheduleDB(t)
	past := time.Now().Add(-time.Hour)
	future := time.Now().Add(time.Hour)
	db.Exec(`INSERT INTO contents (id,tenant_id,status,expired_at) VALUES (1,30,'published',?),(2,40,'published',?)`, past, future)

	var enqueued []uint64
	job := ExpirePublishedContents(db, func(_ context.Context, tenantID uint64) error {
		enqueued = append(enqueued, tenantID)
		return nil
	})
	n, err := job(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("want 1 expired, got %d err=%v", n, err)
	}
	var s1, s2 string
	db.Raw(`SELECT status FROM contents WHERE id=1`).Scan(&s1)
	db.Raw(`SELECT status FROM contents WHERE id=2`).Scan(&s2)
	if s1 != "archived" || s2 != "published" {
		t.Fatalf("statuses = %q %q", s1, s2)
	}
	if len(enqueued) != 1 || enqueued[0] != 30 {
		t.Fatalf("enqueued = %v, want [30]", enqueued)
	}
}

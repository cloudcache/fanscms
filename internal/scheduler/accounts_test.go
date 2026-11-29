package scheduler

import (
	"context"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestEraseDeactivatedAccounts(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	db.Exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT, username TEXT, display_name TEXT, avatar_url TEXT, password TEXT, status TEXT, deactivated_at DATETIME, deleted_at DATETIME)`)
	db.Exec(`CREATE TABLE tenants (id INTEGER PRIMARY KEY, creator_id INTEGER, deleted_at DATETIME)`)
	db.Exec(`CREATE TABLE contents (id INTEGER PRIMARY KEY, author_id INTEGER, deleted_at DATETIME)`)

	old := time.Now().Add(-40 * 24 * time.Hour)
	recent := time.Now().Add(-5 * 24 * time.Hour)
	db.Exec(`INSERT INTO users (id,email,username,password,status,deactivated_at) VALUES
		(1,'a@x.com','alice','hash','deactivated',?),
		(2,'b@x.com','bob','hash','deactivated',?),
		(3,'c@x.com','carol','hash','active',NULL)`, old, recent)
	db.Exec(`INSERT INTO tenants (id,creator_id) VALUES (10,1)`)
	db.Exec(`INSERT INTO contents (id,author_id) VALUES (100,1)`)

	n, err := EraseDeactivatedAccounts(db, 30*24*time.Hour)(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("want 1 erased, got %d err=%v", n, err)
	}

	// user 1 scrubbed + soft-deleted
	var u1 struct {
		Email, Username, Password string
		DeletedAt                 *time.Time
	}
	db.Raw(`SELECT email, username, password, deleted_at FROM users WHERE id=1`).Scan(&u1)
	if u1.Email != "deleted+1@deleted.invalid" || u1.Username != "deleted_1" || u1.Password != "" || u1.DeletedAt == nil {
		t.Fatalf("user1 not erased: %+v", u1)
	}
	// user 2 (recent) untouched; user 3 (active) untouched
	var e2, e3 string
	db.Raw(`SELECT email FROM users WHERE id=2`).Scan(&e2)
	db.Raw(`SELECT email FROM users WHERE id=3`).Scan(&e3)
	if e2 != "b@x.com" || e3 != "c@x.com" {
		t.Fatalf("non-eligible users touched: e2=%s e3=%s", e2, e3)
	}
	// tenant + content soft-deleted
	var td, cd *time.Time
	db.Raw(`SELECT deleted_at FROM tenants WHERE id=10`).Scan(&td)
	db.Raw(`SELECT deleted_at FROM contents WHERE id=100`).Scan(&cd)
	if td == nil || cd == nil {
		t.Fatalf("tenant/content not soft-deleted: td=%v cd=%v", td, cd)
	}
}

package memberhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestWebhookTestSignature(t *testing.T) {
	var gotSig, gotEvent string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get("X-CMS-Signature")
		gotEvent = r.Header.Get("X-CMS-Event")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&MemberWebhook{}); err != nil {
		t.Fatal(err)
	}
	svc := NewServiceWithClient(db, srv.Client())
	w, err := svc.Create(1, srv.URL, "topsecret", []string{"member.subscribed"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Test(context.Background(), 1, w.ID); err != nil {
		t.Fatalf("test: %v", err)
	}
	if gotEvent != "ping" {
		t.Fatalf("event = %q", gotEvent)
	}
	mac := hmac.New(sha256.New, []byte("topsecret"))
	mac.Write(gotBody)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if gotSig != want {
		t.Fatalf("signature = %q, want %q", gotSig, want)
	}
}

func TestWebhookDeliveryRetry(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&MemberWebhook{}, &MemberWebhookDelivery{}); err != nil {
		t.Fatal(err)
	}
	svc := NewServiceWithClient(db, srv.Client())
	hook, err := svc.Create(1, srv.URL, "secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	d := &MemberWebhookDelivery{
		WebhookID: hook.ID, TenantID: 1, Event: "member.subscribed",
		Payload: `{"event":"member.subscribed","tenant_id":1,"data":{}}`,
		Status:  "pending", NextAttemptAt: &now,
	}
	if err := db.Create(d).Error; err != nil {
		t.Fatal(err)
	}

	// First attempt fails and is scheduled for retry.
	if n, err := svc.RetryPending(context.Background()); err != nil || n != 1 {
		t.Fatalf("first retry n=%d err=%v", n, err)
	}
	var after MemberWebhookDelivery
	db.First(&after, d.ID)
	if after.Status != "pending" || after.Attempts != 1 || after.LastError == nil {
		t.Fatalf("after first attempt: %+v", after)
	}
	// Make it due immediately and retry again.
	db.Model(&MemberWebhookDelivery{}).Where("id = ?", d.ID).Update("next_attempt_at", time.Now())
	if n, err := svc.RetryPending(context.Background()); err != nil || n != 1 {
		t.Fatalf("second retry n=%d err=%v", n, err)
	}
	db.First(&after, d.ID)
	if after.Status != "success" || after.Attempts != 2 || after.DeliveredAt == nil {
		t.Fatalf("after second attempt: %+v", after)
	}
}

func TestCleanupDeliveries(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&MemberWebhook{}, &MemberWebhookDelivery{}); err != nil {
		t.Fatal(err)
	}
	svc := NewServiceWithClient(db, http.DefaultClient)
	hook, err := svc.Create(1, "https://example.com/hook", "s", nil)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().AddDate(0, 0, -40)
	recent := time.Now()
	db.Create(&MemberWebhookDelivery{WebhookID: hook.ID, TenantID: 1, Event: "e", Payload: "{}", Status: "success", CreatedAt: old})
	db.Create(&MemberWebhookDelivery{WebhookID: hook.ID, TenantID: 1, Event: "e", Payload: "{}", Status: "failed", CreatedAt: old})
	db.Create(&MemberWebhookDelivery{WebhookID: hook.ID, TenantID: 1, Event: "e", Payload: "{}", Status: "success", CreatedAt: recent})
	db.Create(&MemberWebhookDelivery{WebhookID: hook.ID, TenantID: 1, Event: "e", Payload: "{}", Status: "pending", CreatedAt: old})
	n, err := svc.CleanupDeliveries(context.Background(), time.Now().AddDate(0, 0, -30))
	if err != nil || n != 2 {
		t.Fatalf("cleanup n=%d err=%v, want 2", n, err)
	}
	var remaining int64
	db.Model(&MemberWebhookDelivery{}).Count(&remaining)
	if remaining != 2 {
		t.Fatalf("remaining = %d, want 2 (recent success + old pending)", remaining)
	}
}

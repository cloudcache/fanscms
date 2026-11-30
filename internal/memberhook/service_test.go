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
	svc := NewService(db)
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

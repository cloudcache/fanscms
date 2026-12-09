package mailer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResendSend(t *testing.T) {
	var gotAuth, gotPath string
	var payload map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&payload)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"email_1"}`))
	}))
	defer srv.Close()

	m := NewResend(ResendConfig{APIKey: "re_test", From: "noreply@example.com", FromName: "CMS", BaseURL: srv.URL})
	if !m.Enabled() {
		t.Fatal("expected enabled")
	}
	if err := m.Send(context.Background(), "user@example.com", "你好", "<p>hi</p>"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if gotAuth != "Bearer re_test" {
		t.Fatalf("auth = %q", gotAuth)
	}
	if gotPath != "/emails" {
		t.Fatalf("path = %q", gotPath)
	}
	if payload["subject"] != "你好" || payload["html"] != "<p>hi</p>" {
		t.Fatalf("payload = %#v", payload)
	}
	if payload["from"] != "CMS <noreply@example.com>" {
		t.Fatalf("from = %v", payload["from"])
	}
}

func TestResendSend_Error(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"invalid api key"}`))
	}))
	defer srv.Close()
	m := NewResend(ResendConfig{APIKey: "bad", From: "noreply@example.com", BaseURL: srv.URL})
	if err := m.Send(context.Background(), "u@example.com", "s", "<p>x</p>"); err == nil {
		t.Fatal("expected error on non-2xx")
	}
}

func TestResendDisabled(t *testing.T) {
	m := NewResend(ResendConfig{})
	if m.Enabled() {
		t.Fatal("empty config must be disabled")
	}
	if err := m.Send(context.Background(), "u@example.com", "s", "x"); err == nil {
		t.Fatal("disabled mailer must error")
	}
}

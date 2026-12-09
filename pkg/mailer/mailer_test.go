package mailer

import (
	"strings"
	"testing"
)

func TestEnabled(t *testing.T) {
	if NewSMTP(Config{}).Enabled() {
		t.Fatal("empty host should be disabled")
	}
	if !NewSMTP(Config{Host: "smtp.example.com"}).Enabled() {
		t.Fatal("host set should be enabled")
	}
}

func TestBuildMessage(t *testing.T) {
	m := NewSMTP(Config{Host: "h", From: "no-reply@x.com", FromName: "CMS"})
	msg := string(m.buildMessage("u@y.com", "重置密码", "<b>hi</b>"))
	for _, want := range []string{
		"From: CMS <no-reply@x.com>",
		"To: u@y.com",
		"MIME-Version: 1.0",
		"Content-Type: text/html; charset=UTF-8",
		"<b>hi</b>",
	} {
		if !strings.Contains(msg, want) {
			t.Fatalf("message missing %q:\n%s", want, msg)
		}
	}
	// Non-ASCII subject must be RFC2047-encoded (not raw UTF-8 in the header).
	if strings.Contains(msg, "Subject: 重置密码") {
		t.Fatal("non-ascii subject should be encoded")
	}
	if !strings.Contains(msg, "Subject: =?") {
		t.Fatal("expected encoded-word subject")
	}
}

func TestSend_DisabledErrors(t *testing.T) {
	if err := NewSMTP(Config{}).Send(nil, "a@b.com", "s", "b"); err == nil {
		t.Fatal("disabled mailer should error on Send")
	}
}

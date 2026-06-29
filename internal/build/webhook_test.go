package build

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func ghContext(t *testing.T, sigHeader, sig string) *gin.Context {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/webhooks/git?tenant_id=1", nil)
	if sigHeader != "" {
		c.Request.Header.Set(sigHeader, sig)
	}
	return c
}

func TestVerifySignature_EmptySecretRejected(t *testing.T) {
	h := &WebhookHandler{}
	// Empty secret must fail closed even with a (bogus) signature header present.
	c := ghContext(t, "X-Hub-Signature-256", "sha256=deadbeef")
	if h.verifySignature(c, "", []byte("body")) {
		t.Fatal("empty secret must reject (fail closed)")
	}
	// And with no signature header at all.
	c2 := ghContext(t, "", "")
	if h.verifySignature(c2, "", []byte("body")) {
		t.Fatal("empty secret + no header must reject")
	}
}

func TestVerifySignature_GitHubHMAC(t *testing.T) {
	h := &WebhookHandler{}
	secret := "whsec_abc123"
	body := []byte(`{"ref":"refs/heads/main"}`)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	good := hex.EncodeToString(mac.Sum(nil))

	if !h.verifySignature(ghContext(t, "X-Hub-Signature-256", "sha256="+good), secret, body) {
		t.Fatal("valid GitHub HMAC should pass")
	}
	if h.verifySignature(ghContext(t, "X-Hub-Signature-256", "sha256=bad"), secret, body) {
		t.Fatal("invalid HMAC should fail")
	}
}

func TestVerifySignature_GitLabToken(t *testing.T) {
	h := &WebhookHandler{}
	if !h.verifySignature(ghContext(t, "X-Gitlab-Token", "s3cr3t"), "s3cr3t", []byte("b")) {
		t.Fatal("matching GitLab token should pass")
	}
	if h.verifySignature(ghContext(t, "X-Gitlab-Token", "wrong"), "s3cr3t", []byte("b")) {
		t.Fatal("wrong GitLab token should fail")
	}
}

func TestVerifySignature_NoHeaderWithSecretRejected(t *testing.T) {
	h := &WebhookHandler{}
	// Secret configured but no signature header → reject.
	if h.verifySignature(ghContext(t, "", ""), "s3cr3t", []byte("b")) {
		t.Fatal("no signature header with secret set must reject")
	}
}

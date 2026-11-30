package mailer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ResendConfig holds Resend (https://resend.com) API settings.
type ResendConfig struct {
	APIKey   string
	From     string // verified sender, e.g. "CMS <noreply@example.com>"
	FromName string
	BaseURL  string // optional override (tests); defaults to https://api.resend.com
}

// ResendMailer delivers email through the Resend HTTP API.
type ResendMailer struct {
	cfg    ResendConfig
	client *http.Client
}

// NewResend builds a Resend mailer.
func NewResend(cfg ResendConfig) *ResendMailer {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		cfg.BaseURL = "https://api.resend.com"
	}
	return &ResendMailer{cfg: cfg, client: &http.Client{Timeout: 15 * time.Second}}
}

// Enabled reports whether an API key and sender are configured.
func (m *ResendMailer) Enabled() bool {
	return m != nil && strings.TrimSpace(m.cfg.APIKey) != "" && strings.TrimSpace(m.cfg.From) != ""
}

// Send delivers an HTML email via Resend.
func (m *ResendMailer) Send(ctx context.Context, to, subject, htmlBody string) error {
	if !m.Enabled() {
		return fmt.Errorf("resend: not configured")
	}
	from := m.cfg.From
	if m.cfg.FromName != "" && !strings.Contains(from, "<") {
		from = fmt.Sprintf("%s <%s>", m.cfg.FromName, from)
	}
	payload := map[string]interface{}{
		"from":    from,
		"to":      []string{to},
		"subject": subject,
		"html":    htmlBody,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(m.cfg.BaseURL, "/")+"/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("resend: request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("resend: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(snippet)))
	}
	return nil
}

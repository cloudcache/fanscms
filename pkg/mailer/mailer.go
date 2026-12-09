// Package mailer provides transactional email delivery over SMTP. It replaces the
// log-only fallback that left password reset (and any future verification/
// notification) non-functional in production (report 12 §P1).
package mailer

import (
	"context"
	"crypto/tls"
	"fmt"
	"mime"
	"net/smtp"
	"strings"
)

// Config holds SMTP connection settings. Host empty ⇒ mailer disabled.
type Config struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string // envelope + header From address
	FromName string // display name
	// TLS mode: "starttls" (default, port 587), "tls" (implicit, port 465), "none".
	TLS string
}

// Sender is the transactional email transport used by the application.
type Sender interface {
	Send(ctx context.Context, to, subject, htmlBody string) error
	Enabled() bool
}

// SMTPMailer sends email via SMTP.
type SMTPMailer struct{ cfg Config }

// NewSMTP builds an SMTP mailer.
func NewSMTP(cfg Config) *SMTPMailer {
	if cfg.From == "" {
		cfg.From = cfg.Username
	}
	return &SMTPMailer{cfg: cfg}
}

// Enabled reports whether a host is configured.
func (m *SMTPMailer) Enabled() bool { return m != nil && strings.TrimSpace(m.cfg.Host) != "" }

// Send delivers an HTML email. No-op error when disabled so callers can wire it
// unconditionally.
func (m *SMTPMailer) Send(_ context.Context, to, subject, htmlBody string) error {
	if !m.Enabled() {
		return fmt.Errorf("mailer: not configured")
	}
	addr := fmt.Sprintf("%s:%d", m.cfg.Host, m.cfg.Port)
	msg := m.buildMessage(to, subject, htmlBody)
	var auth smtp.Auth
	if m.cfg.Username != "" {
		auth = smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.cfg.Host)
	}

	if strings.EqualFold(m.cfg.TLS, "tls") {
		return m.sendImplicitTLS(addr, auth, to, msg)
	}
	// STARTTLS (or plain for "none"): smtp.SendMail upgrades to TLS when the server
	// advertises STARTTLS, and authenticates over the encrypted channel.
	return smtp.SendMail(addr, auth, m.cfg.From, []string{to}, msg)
}

// sendImplicitTLS dials a TLS socket first (SMTPS, port 465).
func (m *SMTPMailer) sendImplicitTLS(addr string, auth smtp.Auth, to string, msg []byte) error {
	conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: m.cfg.Host})
	if err != nil {
		return err
	}
	c, err := smtp.NewClient(conn, m.cfg.Host)
	if err != nil {
		return err
	}
	defer c.Close()
	if auth != nil {
		if err := c.Auth(auth); err != nil {
			return err
		}
	}
	if err := c.Mail(m.cfg.From); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func (m *SMTPMailer) buildMessage(to, subject, htmlBody string) []byte {
	from := m.cfg.From
	if m.cfg.FromName != "" {
		from = fmt.Sprintf("%s <%s>", m.cfg.FromName, m.cfg.From)
	}
	var b strings.Builder
	b.WriteString("From: " + from + "\r\n")
	b.WriteString("To: " + to + "\r\n")
	b.WriteString("Subject: " + encodeHeader(subject) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
	b.WriteString("\r\n")
	b.WriteString(htmlBody)
	return []byte(b.String())
}

// encodeHeader RFC 2047-encodes a header value so non-ASCII subjects render.
func encodeHeader(s string) string {
	return mime.QEncoding.Encode("utf-8", s)
}

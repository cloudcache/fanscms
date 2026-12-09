package memberhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Service manages member webhooks and delivers events with HMAC signatures.
type Service struct {
	db           *gorm.DB
	client       *http.Client
	allowPrivate bool
}

// NewService builds a webhook service whose HTTP client refuses private/loopback
// targets (SSRF protection).
func NewService(db *gorm.DB) *Service {
	return &Service{db: db, client: safeHTTPClient()}
}

// NewServiceWithClient is used by tests to inject a client that may reach
// loopback (httptest) servers.
func NewServiceWithClient(db *gorm.DB, client *http.Client) *Service {
	return &Service{db: db, client: client, allowPrivate: true}
}

func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

// safeHTTPClient resolves each dial target and refuses private/loopback addresses,
// including after redirects (redirects are also capped).
func safeHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			for _, ip := range ips {
				if isBlockedIP(ip.IP) {
					return nil, fmt.Errorf("blocked webhook target address")
				}
			}
			if len(ips) == 0 {
				return nil, fmt.Errorf("webhook target could not be resolved")
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}
	return &http.Client{
		Timeout:   5 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

var validEvents = map[string]bool{
	"member.subscribed":           true,
	"member.trial_started":        true,
	"member.canceled":             true,
	"member.resumed":              true,
	"member.label_changed":        true,
	"member.newsletter_opted_out": true,
	"member.refunded":             true,
	"member.imported":             true,
}

func splitEvents(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func normalizeEvents(events []string) (string, error) {
	if len(events) == 0 {
		return "", nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(events))
	for _, e := range events {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		if !validEvents[e] {
			return "", fmt.Errorf("unknown event %q", e)
		}
		if !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	return strings.Join(out, ","), nil
}

func (s *Service) validateURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("invalid webhook url")
	}
	if s != nil && s.allowPrivate {
		return nil
	}
	ips, err := net.LookupIP(u.Hostname())
	if err != nil || len(ips) == 0 {
		return errors.New("webhook host could not be resolved")
	}
	for _, ip := range ips {
		if isBlockedIP(ip) {
			return errors.New("webhook url must not target a private or local address")
		}
	}
	return nil
}

func (s *Service) List(tenantID uint64) ([]MemberWebhookView, error) {
	var rows []MemberWebhook
	if err := s.db.Where("tenant_id = ?", tenantID).Order("id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]MemberWebhookView, 0, len(rows))
	for _, r := range rows {
		out = append(out, MemberWebhookView{ID: r.ID, URL: r.URL, Events: splitEvents(r.Events), Active: r.Active, CreatedAt: r.CreatedAt})
	}
	return out, nil
}

func (s *Service) Create(tenantID uint64, rawURL, secret string, events []string) (*MemberWebhookView, error) {
	if err := s.validateURL(rawURL); err != nil {
		return nil, err
	}
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("secret is required")
	}
	ev, err := normalizeEvents(events)
	if err != nil {
		return nil, err
	}
	w := &MemberWebhook{TenantID: tenantID, URL: strings.TrimSpace(rawURL), Secret: secret, Events: ev, Active: true}
	if err := s.db.Create(w).Error; err != nil {
		return nil, err
	}
	return &MemberWebhookView{ID: w.ID, URL: w.URL, Events: splitEvents(w.Events), Active: w.Active, CreatedAt: w.CreatedAt}, nil
}

func (s *Service) Update(tenantID, id uint64, rawURL, secret string, events []string, active *bool) (*MemberWebhookView, error) {
	var w MemberWebhook
	if err := s.db.Where("tenant_id = ? AND id = ?", tenantID, id).First(&w).Error; err != nil {
		return nil, err
	}
	updates := map[string]interface{}{}
	if strings.TrimSpace(rawURL) != "" {
		if err := s.validateURL(rawURL); err != nil {
			return nil, err
		}
		updates["url"] = strings.TrimSpace(rawURL)
	}
	if strings.TrimSpace(secret) != "" {
		updates["secret"] = secret
	}
	if events != nil {
		ev, err := normalizeEvents(events)
		if err != nil {
			return nil, err
		}
		updates["events"] = ev
	}
	if active != nil {
		updates["active"] = *active
	}
	if len(updates) > 0 {
		if err := s.db.Model(&w).Updates(updates).Error; err != nil {
			return nil, err
		}
	}
	_ = s.db.First(&w, id)
	return &MemberWebhookView{ID: w.ID, URL: w.URL, Events: splitEvents(w.Events), Active: w.Active, CreatedAt: w.CreatedAt}, nil
}

func (s *Service) Delete(tenantID, id uint64) error {
	return s.db.Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&MemberWebhook{}).Error
}

// Test sends a ping event to one webhook synchronously.
func (s *Service) Test(ctx context.Context, tenantID, id uint64) error {
	var w MemberWebhook
	if err := s.db.Where("tenant_id = ? AND id = ?", tenantID, id).First(&w).Error; err != nil {
		return err
	}
	return s.send(ctx, &w, "ping", map[string]interface{}{"message": "member webhook test"})
}

// Emit persists a durable delivery for each matching active webhook, then
// attempts delivery asynchronously (failures are retried by the scheduler).
func (s *Service) Emit(tenantID uint64, event string, data map[string]interface{}) {
	if s == nil || s.db == nil || tenantID == 0 || event == "" {
		return
	}
	var hooks []MemberWebhook
	if err := s.db.Where("tenant_id = ? AND active = TRUE", tenantID).Find(&hooks).Error; err != nil {
		return
	}
	if len(hooks) == 0 {
		return
	}
	body, err := buildBody(tenantID, event, data)
	if err != nil {
		return
	}
	now := time.Now()
	var deliveries []*MemberWebhookDelivery
	for i := range hooks {
		h := hooks[i]
		evs := splitEvents(h.Events)
		if len(evs) > 0 && !contains(evs, event) {
			continue
		}
		d := &MemberWebhookDelivery{
			WebhookID: h.ID, TenantID: tenantID, Event: event, Payload: string(body),
			Status: "pending", NextAttemptAt: &now,
		}
		if err := s.db.Create(d).Error; err != nil {
			log.Printf("[memberhook] persist delivery %s for tenant %d failed: %v", event, tenantID, err)
			continue
		}
		deliveries = append(deliveries, d)
	}
	if len(deliveries) == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, d := range deliveries {
			var h MemberWebhook
			if err := s.db.First(&h, d.WebhookID).Error; err != nil {
				continue
			}
			s.deliver(ctx, &h, d)
		}
	}()
}

const maxDeliveryAttempts = 5

func buildBody(tenantID uint64, event string, data map[string]interface{}) ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"event":     event,
		"tenant_id": tenantID,
		"data":      data,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

func deliveryBackoff(attempts int) time.Duration {
	d := time.Duration(1<<uint(attempts)) * time.Minute
	if d > time.Hour {
		d = time.Hour
	}
	return d
}

// deliver performs one delivery attempt and persists the attempt/backoff state.
func (s *Service) deliver(ctx context.Context, h *MemberWebhook, d *MemberWebhookDelivery) {
	if h == nil || d == nil {
		return
	}
	sentAt := time.Now()
	err := s.sendBody(ctx, h, []byte(d.Payload), d.Event)
	d.Attempts++
	updates := map[string]interface{}{"attempts": d.Attempts}
	if err != nil {
		log.Printf("[memberhook] deliver %s to tenant %d failed (attempt %d): %v", d.Event, d.TenantID, d.Attempts, err)
		msg := err.Error()
		updates["last_error"] = msg
		if d.Attempts >= maxDeliveryAttempts {
			updates["status"] = "failed"
			updates["next_attempt_at"] = nil
		} else {
			next := time.Now().Add(deliveryBackoff(d.Attempts))
			updates["status"] = "pending"
			updates["next_attempt_at"] = next
		}
	} else {
		updates["status"] = "success"
		updates["delivered_at"] = sentAt
		updates["next_attempt_at"] = nil
		updates["last_error"] = nil
	}
	s.db.Model(&MemberWebhookDelivery{}).Where("id = ?", d.ID).Updates(updates)
}

// RetryPending retries due pending deliveries (scheduler job).
func (s *Service) RetryPending(ctx context.Context) (int, error) {
	if s == nil || s.db == nil {
		return 0, nil
	}
	now := time.Now()
	var due []MemberWebhookDelivery
	if err := s.db.Where("status = ? AND attempts < ? AND (next_attempt_at IS NULL OR next_attempt_at <= ?)",
		"pending", maxDeliveryAttempts, now).Order("id ASC").Limit(50).Find(&due).Error; err != nil {
		return 0, err
	}
	processed := 0
	for i := range due {
		d := due[i]
		var h MemberWebhook
		if err := s.db.First(&h, d.WebhookID).Error; err != nil {
			continue // webhook deleted → cascade should remove, skip defensively
		}
		if !h.Active {
			continue
		}
		s.deliver(ctx, &h, &d)
		processed++
	}
	return processed, nil
}

// RetryDelivery resets one delivery for an immediate manual retry.
func (s *Service) RetryDelivery(tenantID, id uint64) error {
	now := time.Now()
	return s.db.Model(&MemberWebhookDelivery{}).
		Where("tenant_id = ? AND id = ?", tenantID, id).
		Updates(map[string]interface{}{
			"status": "pending", "attempts": 0, "next_attempt_at": now, "last_error": nil,
		}).Error
}

// ListDeliveries returns delivery history for a tenant (optionally filtered).
func (s *Service) ListDeliveries(tenantID, webhookID uint64, status string, page, perPage int) ([]MemberWebhookDeliveryView, int64, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	q := s.db.Model(&MemberWebhookDelivery{}).Where("tenant_id = ?", tenantID)
	if webhookID > 0 {
		q = q.Where("webhook_id = ?", webhookID)
	}
	if strings.TrimSpace(status) != "" {
		q = q.Where("status = ?", strings.TrimSpace(status))
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var rows []MemberWebhookDelivery
	if err := q.Order("id DESC").Offset((page - 1) * perPage).Limit(perPage).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]MemberWebhookDeliveryView, 0, len(rows))
	for _, d := range rows {
		out = append(out, MemberWebhookDeliveryView{
			ID: d.ID, WebhookID: d.WebhookID, Event: d.Event, Status: d.Status,
			Attempts: d.Attempts, LastError: d.LastError, NextAttemptAt: d.NextAttemptAt,
			DeliveredAt: d.DeliveredAt, CreatedAt: d.CreatedAt,
		})
	}
	return out, total, nil
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (s *Service) send(ctx context.Context, h *MemberWebhook, event string, data map[string]interface{}) error {
	body, err := buildBody(h.TenantID, event, data)
	if err != nil {
		return err
	}
	return s.sendBody(ctx, h, body, event)
}

func (s *Service) sendBody(ctx context.Context, h *MemberWebhook, body []byte, event string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	mac := hmac.New(sha256.New, []byte(h.Secret))
	mac.Write(body)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CMS-Event", event)
	req.Header.Set("X-CMS-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// CleanupDeliveries deletes terminal (success/failed) delivery records older than
// the cutoff. Pending/retrying rows are retained.
func (s *Service) CleanupDeliveries(ctx context.Context, cutoff time.Time) (int, error) {
	if s == nil || s.db == nil {
		return 0, nil
	}
	res := s.db.WithContext(ctx).
		Where("status IN ? AND created_at < ?", []string{"success", "failed"}, cutoff).
		Delete(&MemberWebhookDelivery{})
	return int(res.RowsAffected), res.Error
}

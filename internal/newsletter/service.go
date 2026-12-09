package newsletter

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"cms/internal/plangate"
	"cms/pkg/mailer"
	"cms/pkg/utils"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// Service implements member labels/segments and newsletters.
// EventEmitter delivers member lifecycle webhooks (implemented by memberhook.Service).
type EventEmitter interface {
	Emit(tenantID uint64, event string, data map[string]interface{})
}

type Service struct {
	db      *gorm.DB
	sender  mailer.Sender
	secret  string
	baseURL string
	emitter EventEmitter
}

// SetEventEmitter installs the member webhook emitter.
func (s *Service) SetEventEmitter(e EventEmitter) { s.emitter = e }

// NewService builds a newsletter service.
func NewService(db *gorm.DB, sender mailer.Sender, secret, baseURL string) *Service {
	return &Service{db: db, sender: sender, secret: secret, baseURL: strings.TrimRight(baseURL, "/")}
}

// ── Labels ──────────────────────────────────────────────────────────────────

func (s *Service) ListLabels(tenantID uint64) ([]MemberLabel, error) {
	var labels []MemberLabel
	err := s.db.Where("tenant_id = ?", tenantID).Order("name ASC").Find(&labels).Error
	return labels, err
}

func (s *Service) CreateLabel(tenantID uint64, name string, color *string) (*MemberLabel, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("label name is required")
	}
	base := utils.Slugify(name)
	if base == "" {
		base = "label"
	}
	slug := base
	for i := 2; i < 1000; i++ {
		var count int64
		s.db.Model(&MemberLabel{}).Where("tenant_id = ? AND slug = ?", tenantID, slug).Count(&count)
		if count == 0 {
			break
		}
		slug = fmt.Sprintf("%s-%d", base, i)
	}
	label := &MemberLabel{TenantID: tenantID, Name: name, Slug: slug, Color: color}
	if err := s.db.Create(label).Error; err != nil {
		return nil, err
	}
	return label, nil
}

func (s *Service) DeleteLabel(tenantID, id uint64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("tenant_id = ? AND label_id = ?", tenantID, id).Delete(&MemberLabelAssignment{}).Error; err != nil {
			return err
		}
		return tx.Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&MemberLabel{}).Error
	})
}

// SetMemberLabels replaces the labels assigned to a member for a tenant.
func (s *Service) SetMemberLabels(tenantID, userID uint64, labelIDs []uint64) error {
	if userID == 0 {
		return errors.New("invalid member")
	}
	// Validate labels belong to this tenant.
	if len(labelIDs) > 0 {
		var count int64
		s.db.Model(&MemberLabel{}).Where("tenant_id = ? AND id IN ?", tenantID, labelIDs).Count(&count)
		if int(count) != len(labelIDs) {
			return errors.New("some labels do not exist")
		}
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("tenant_id = ? AND user_id = ?", tenantID, userID).Delete(&MemberLabelAssignment{}).Error; err != nil {
			return err
		}
		for _, lid := range labelIDs {
			if err := tx.Create(&MemberLabelAssignment{TenantID: tenantID, UserID: userID, LabelID: lid}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// ── Members ─────────────────────────────────────────────────────────────────

func (s *Service) ListMembers(tenantID uint64, search string, labelID uint64, page, perPage int) ([]MemberRow, int64, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	base := ` FROM users u
		LEFT JOIN visitor_subscriptions vs ON vs.id = (
			SELECT MAX(x.id) FROM visitor_subscriptions x WHERE x.tenant_id = ? AND x.user_id = u.id
		)
		LEFT JOIN visitor_plans vp ON vp.id = vs.plan_id
		WHERE u.deleted_at IS NULL
		  AND EXISTS (SELECT 1 FROM visitor_subscriptions vs2 WHERE vs2.tenant_id = ? AND vs2.user_id = u.id)`
	args := []interface{}{tenantID, tenantID}
	if search = strings.TrimSpace(search); search != "" {
		like := "%" + search + "%"
		base += " AND (u.username LIKE ? OR u.email LIKE ? OR u.display_name LIKE ?)"
		args = append(args, like, like, like)
	}
	if labelID > 0 {
		base += " AND EXISTS (SELECT 1 FROM member_label_assignments a WHERE a.tenant_id = ? AND a.user_id = u.id AND a.label_id = ?)"
		args = append(args, tenantID, labelID)
	}

	var total int64
	if err := s.db.Raw("SELECT COUNT(*) "+base, args...).Scan(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []MemberRow
	selectSQL := `SELECT u.id AS user_id, u.username, u.email, COALESCE(u.display_name,'') AS display_name,
		COALESCE(vs.status,'') AS sub_status, COALESCE(vp.name,'') AS plan_name, vs.expires_at ` + base + ` ORDER BY u.id DESC LIMIT ? OFFSET ?`
	qargs := append(append([]interface{}{}, args...), perPage, (page-1)*perPage)
	if err := s.db.Raw(selectSQL, qargs...).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	if len(rows) == 0 {
		return rows, total, nil
	}

	// Batch-load labels.
	ids := make([]uint64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.UserID)
	}
	type labelRow struct {
		UserID uint64  `gorm:"column:user_id"`
		ID     uint64  `gorm:"column:id"`
		Name   string  `gorm:"column:name"`
		Slug   string  `gorm:"column:slug"`
		Color  *string `gorm:"column:color"`
	}
	var lrows []labelRow
	s.db.Raw(`SELECT a.user_id, l.id, l.name, l.slug, l.color
		FROM member_label_assignments a JOIN member_labels l ON l.id = a.label_id
		WHERE a.tenant_id = ? AND a.user_id IN ?`, tenantID, ids).Scan(&lrows)
	byUser := map[uint64][]MemberLabel{}
	for _, lr := range lrows {
		byUser[lr.UserID] = append(byUser[lr.UserID], MemberLabel{ID: lr.ID, Name: lr.Name, Slug: lr.Slug, Color: lr.Color})
	}
	for i := range rows {
		rows[i].Labels = byUser[rows[i].UserID]
		if rows[i].Labels == nil {
			rows[i].Labels = []MemberLabel{}
		}
	}
	return rows, total, nil
}

// ── Campaigns ───────────────────────────────────────────────────────────────

type recipient struct {
	UserID uint64 `gorm:"column:user_id"`
	Email  string `gorm:"column:email"`
}

func (s *Service) audience(tenantID uint64, audienceType string, labelID, segmentID *uint64) ([]recipient, error) {
	q := `SELECT DISTINCT vs.user_id, u.email
		FROM visitor_subscriptions vs
		JOIN users u ON u.id = vs.user_id
		LEFT JOIN member_newsletter_prefs p ON p.tenant_id = vs.tenant_id AND p.user_id = vs.user_id
		WHERE vs.tenant_id = ? AND vs.status IN ('active','trialing','grace_period','past_due')
		  AND (p.opted_out IS NULL OR p.opted_out = FALSE)
		  AND u.deleted_at IS NULL AND u.email <> ''`
	args := []interface{}{tenantID}
	switch audienceType {
	case "", "all":
	case "paid":
		q += " AND EXISTS (SELECT 1 FROM visitor_plans vp WHERE vp.id = vs.plan_id AND vp.price > 0)"
	case "free":
		q += " AND EXISTS (SELECT 1 FROM visitor_plans vp WHERE vp.id = vs.plan_id AND (vp.price = 0 OR vp.billing_cycle = 'free'))"
	case "label":
		if labelID == nil || *labelID == 0 {
			return nil, errors.New("label audience requires label_id")
		}
		q += " AND EXISTS (SELECT 1 FROM member_label_assignments a WHERE a.tenant_id = vs.tenant_id AND a.user_id = vs.user_id AND a.label_id = ?)"
		args = append(args, *labelID)
	case "segment":
		if segmentID == nil || *segmentID == 0 {
			return nil, errors.New("segment audience requires segment_id")
		}
		var seg MemberSegment
		if err := s.db.Where("tenant_id = ? AND id = ?", tenantID, *segmentID).First(&seg).Error; err != nil {
			return nil, errors.New("segment not found")
		}
		cond, condArgs, err := segmentConditions(seg.RulesJSON)
		if err != nil {
			return nil, err
		}
		if cond != "" {
			q += " AND (" + cond + ")"
			args = append(args, condArgs...)
		}
	default:
		return nil, errors.New("invalid audience type")
	}
	var out []recipient
	if err := s.db.Raw(q, args...).Scan(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Service) ListCampaigns(tenantID uint64) ([]NewsletterCampaign, error) {
	var out []NewsletterCampaign
	err := s.db.Where("tenant_id = ?", tenantID).Order("id DESC").Limit(100).Find(&out).Error
	return out, err
}

func (s *Service) CreateCampaign(tenantID, createdBy uint64, subject, bodyHTML, audienceType string, labelID, segmentID *uint64) (*NewsletterCampaign, error) {
	subject = strings.TrimSpace(subject)
	bodyHTML = strings.TrimSpace(bodyHTML)
	if subject == "" || bodyHTML == "" {
		return nil, errors.New("subject and body are required")
	}
	if audienceType == "" {
		audienceType = "all"
	}
	c := &NewsletterCampaign{
		TenantID:     tenantID,
		Subject:      subject,
		BodyHTML:     bodyHTML,
		AudienceType: audienceType,
		LabelID:      labelID,
		SegmentID:    segmentID,
		Status:       "draft",
	}
	cb := createdBy
	c.CreatedBy = &cb
	if err := s.db.Create(c).Error; err != nil {
		return nil, err
	}
	return c, nil
}

// QueueCampaign moves a draft to queued (the scheduler sends it).
func (s *Service) QueueCampaign(tenantID, id uint64) (*NewsletterCampaign, error) {
	var c NewsletterCampaign
	if err := s.db.Where("tenant_id = ? AND id = ?", tenantID, id).First(&c).Error; err != nil {
		return nil, err
	}
	if c.Status != "draft" && c.Status != "failed" {
		return nil, errors.New("campaign cannot be queued in its current status")
	}
	recips, err := s.audience(tenantID, c.AudienceType, c.LabelID, c.SegmentID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if err := s.db.Model(&c).Updates(map[string]interface{}{
		"status":          "queued",
		"recipient_count": len(recips),
		"queued_at":       now,
	}).Error; err != nil {
		return nil, err
	}
	c.Status = "queued"
	c.RecipientCount = len(recips)
	c.QueuedAt = &now
	return &c, nil
}

// SendQueued sends queued campaigns. Idempotent per recipient via newsletter_deliveries.
func (s *Service) SendQueued(ctx context.Context) (int, error) {
	if s.db == nil {
		return 0, nil
	}
	if s.sender == nil || !s.sender.Enabled() {
		return 0, errors.New("newsletter: mailer not configured")
	}
	const maxPerRun = 500
	const maxAttempts = 3

	// Recover campaigns stuck in 'sending' after a crash/timeout.
	s.db.Model(&NewsletterCampaign{}).
		Where("status = ? AND updated_at < ?", "sending", time.Now().Add(-30*time.Minute)).
		Update("status", "queued")

	var campaigns []NewsletterCampaign
	if err := s.db.Where("status = ?", "queued").Order("id ASC").Limit(10).Find(&campaigns).Error; err != nil {
		return 0, err
	}
	handled := 0
	for _, c := range campaigns {
		// Atomically claim the campaign so the scheduler and an immediate send
		// cannot both deliver the same newsletter.
		claim := s.db.Model(&NewsletterCampaign{}).
			Where("id = ? AND status = ?", c.ID, "queued").
			Update("status", "sending")
		if claim.Error != nil || claim.RowsAffected == 0 {
			continue
		}
		recips, err := s.audience(c.TenantID, c.AudienceType, c.LabelID, c.SegmentID)
		if err != nil {
			s.db.Model(&NewsletterCampaign{}).Where("id = ?", c.ID).Update("status", "failed")
			continue
		}

		processed := 0
		for _, r := range recips {
			var d NewsletterDelivery
			found := s.db.Where("campaign_id = ? AND user_id = ?", c.ID, r.UserID).First(&d).Error == nil
			if found {
				if d.Status == "sent" {
					continue
				}
				if d.Status == "failed" && d.Attempts >= maxAttempts {
					continue // exhausted retries
				}
			}
			if processed >= maxPerRun {
				break // throttle: continue on the next scheduler tick
			}
			if !found {
				d = NewsletterDelivery{
					CampaignID: c.ID, TenantID: c.TenantID, UserID: r.UserID, Email: r.Email, Status: "pending",
				}
				if err := s.db.Create(&d).Error; err != nil {
					continue
				}
			}
			attempts := d.Attempts + 1
			html := s.wrapEmail(c, r.UserID, d.ID)
			sendErr := s.sender.Send(ctx, r.Email, c.Subject, html)
			now := time.Now()
			if sendErr != nil {
				s.updateDelivery(d.ID, "failed", sendErr.Error(), attempts, nil)
			} else {
				s.updateDelivery(d.ID, "sent", "", attempts, &now)
			}
			processed++
		}

		var sent, terminalFailed, retryable int64
		s.db.Model(&NewsletterDelivery{}).Where("campaign_id = ? AND status = 'sent'", c.ID).Count(&sent)
		s.db.Model(&NewsletterDelivery{}).Where("campaign_id = ? AND status = 'failed' AND attempts >= ?", c.ID, maxAttempts).Count(&terminalFailed)
		s.db.Model(&NewsletterDelivery{}).Where("campaign_id = ? AND status = 'failed' AND attempts < ?", c.ID, maxAttempts).Count(&retryable)
		pending := int64(len(recips)) - (sent + terminalFailed + retryable)

		status := "sent"
		if retryable > 0 || pending > 0 {
			status = "queued" // retry on the next tick (bounded by maxAttempts / throttle)
		} else if sent == 0 && terminalFailed > 0 {
			status = "failed"
		}
		updates := map[string]interface{}{
			"status":       status,
			"sent_count":   sent,
			"failed_count": terminalFailed,
		}
		if status != "queued" {
			updates["sent_at"] = time.Now()
		}
		s.db.Model(&NewsletterCampaign{}).Where("id = ?", c.ID).Updates(updates)
		handled++
	}
	return handled, nil
}

func (s *Service) updateDelivery(id uint64, status, errMsg string, attempts int, sentAt *time.Time) {
	updates := map[string]interface{}{
		"status":   status,
		"attempts": attempts,
		"sent_at":  sentAt,
		"error":    nilIfEmpty(errMsg),
	}
	s.db.Model(&NewsletterDelivery{}).Where("id = ?", id).Updates(updates)
}

func nilIfEmpty(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

func (s *Service) wrapEmail(c NewsletterCampaign, userID uint64, deliveryID uint64) string {
	unsub := s.baseURL + "/api/v1/newsletters/unsubscribe?token=" + s.UnsubscribeToken(c.TenantID, userID)
	pixel := ""
	if s.baseURL != "" && deliveryID > 0 {
		openURL := fmt.Sprintf("%s/api/v1/newsletters/open?d=%d&t=%s", s.baseURL, deliveryID, s.OpenToken(deliveryID))
		pixel = fmt.Sprintf(`<img src="%s" width="1" height="1" alt="" style="display:block;border:0;outline:none;text-decoration:none">`, openURL)
	}
	return c.BodyHTML + fmt.Sprintf(
		`<hr style="margin:32px 0;border:none;border-top:1px solid #eee"><p style="font-size:12px;color:#888">不想再收到此类邮件？<a href="%s">退订</a></p>%s`,
		unsub, pixel)
}

// OpenToken signs a newsletter open-tracking pixel URL.
func (s *Service) OpenToken(deliveryID uint64) string {
	mac := hmac.New(sha256.New, []byte(s.secret))
	mac.Write([]byte(fmt.Sprintf("open:%d", deliveryID)))
	return hex.EncodeToString(mac.Sum(nil))
}

// RecordOpen marks a delivery as opened (idempotent first-open timestamp).
func (s *Service) RecordOpen(deliveryID uint64, token string) error {
	if deliveryID == 0 {
		return errors.New("invalid delivery")
	}
	if !hmac.Equal([]byte(s.OpenToken(deliveryID)), []byte(token)) {
		return errors.New("invalid token")
	}
	now := time.Now()
	return s.db.Model(&NewsletterDelivery{}).Where("id = ?", deliveryID).Updates(map[string]interface{}{
		"opened_at":  gorm.Expr("COALESCE(opened_at, ?)", now),
		"open_count": gorm.Expr("open_count + 1"),
	}).Error
}

// ── Unsubscribe tokens ──────────────────────────────────────────────────────

func (s *Service) UnsubscribeToken(tenantID, userID uint64) string {
	msg := fmt.Sprintf("%d:%d", tenantID, userID)
	mac := hmac.New(sha256.New, []byte(s.secret))
	mac.Write([]byte(msg))
	sig := hex.EncodeToString(mac.Sum(nil))
	return fmt.Sprintf("%d.%d.%s", tenantID, userID, sig)
}

func (s *Service) Unsubscribe(token string) error {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 3 {
		return errors.New("invalid token")
	}
	tenantID, err1 := strconv.ParseUint(parts[0], 10, 64)
	userID, err2 := strconv.ParseUint(parts[1], 10, 64)
	if err1 != nil || err2 != nil || tenantID == 0 || userID == 0 {
		return errors.New("invalid token")
	}
	expected := s.UnsubscribeToken(tenantID, userID)
	if !hmac.Equal([]byte(expected), []byte(token)) {
		return errors.New("invalid token")
	}
	var pref MemberNewsletterPref
	err := s.db.Where("tenant_id = ? AND user_id = ?", tenantID, userID).First(&pref).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return s.db.Create(&MemberNewsletterPref{TenantID: tenantID, UserID: userID, OptedOut: true}).Error
	}
	if err != nil {
		return err
	}
	err = s.db.Model(&pref).Update("opted_out", true).Error
	if err == nil && s.emitter != nil {
		s.emitter.Emit(tenantID, "member.newsletter_opted_out", map[string]interface{}{"user_id": userID})
	}
	return err
}

// ── Member import / export ──────────────────────────────────────────────────

// ImportSummary reports a CSV import outcome.
type ImportSummary struct {
	Created        int      `json:"created"`
	Updated        int      `json:"updated"`
	Subscribed     int      `json:"subscribed"`
	LabelsAssigned int      `json:"labels_assigned"`
	Skipped        int      `json:"skipped"`
	Errors         []string `json:"errors"`
}

// ImportMembersCSV imports members from CSV. Expected (case-insensitive) columns:
// email (required), username, display_name, labels (;-separated),
// newsletter (true/false or subscribed/unsubscribed).
func (s *Service) ImportMembersCSV(tenantID uint64, r io.Reader) (*ImportSummary, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read csv header: %w", err)
	}
	col := map[string]int{}
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(h))] = i
	}
	if _, ok := col["email"]; !ok {
		return nil, errors.New("CSV 缺少 email 列")
	}
	freePlanID, err := s.ensureFreePlan(tenantID)
	if err != nil {
		return nil, err
	}

	summary := &ImportSummary{Errors: []string{}}
	rows := 0
	for {
		rec, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			summary.Skipped++
			if len(summary.Errors) < 20 {
				summary.Errors = append(summary.Errors, fmt.Sprintf("row %d: %v", rows+2, err))
			}
			continue
		}
		rows++
		if rows > 10000 {
			return nil, errors.New("单次最多导入 10000 行")
		}
		get := func(name string) string {
			if i, ok := col[name]; ok && i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		email := strings.ToLower(get("email"))
		if email == "" || !strings.Contains(email, "@") {
			summary.Skipped++
			if len(summary.Errors) < 20 {
				summary.Errors = append(summary.Errors, fmt.Sprintf("row %d: invalid email", rows+1))
			}
			continue
		}
		displayName := get("display_name")
		if displayName == "" {
			displayName = get("name")
		}
		userID, created, err := s.upsertMember(tenantID, email, get("username"), displayName)
		if err != nil {
			summary.Skipped++
			if len(summary.Errors) < 20 {
				summary.Errors = append(summary.Errors, fmt.Sprintf("%s: %v", email, err))
			}
			continue
		}
		if created {
			summary.Created++
		} else {
			summary.Updated++
		}
		if err := s.ensureMemberSubscription(tenantID, userID, freePlanID); err != nil {
			summary.Skipped++
			continue
		}
		summary.Subscribed++

		if raw := get("labels"); raw != "" {
			for _, name := range splitLabelNames(raw) {
				count, err := s.ensureLabelAssignment(tenantID, userID, name)
				if err == nil {
					summary.LabelsAssigned += count
				}
			}
		}
		if v, ok := firstNonEmptyValue(get("newsletter"), get("subscribed"), get("newsletter_subscribed")); ok {
			optedOut := !truthy(v)
			s.setOptOut(tenantID, userID, optedOut)
		}
	}
	if s.emitter != nil {
		s.emitter.Emit(tenantID, "member.imported", map[string]interface{}{
			"imported": summary.Created + summary.Updated, "subscribed": summary.Subscribed,
		})
	}
	return summary, nil
}

func firstNonEmptyValue(values ...string) (string, bool) {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v, true
		}
	}
	return "", false
}

func truthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "y", "subscribed", "on":
		return true
	}
	return false
}

func splitLabelNames(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ';' || r == '|' })
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// ensureFreePlan returns a free visitor plan for the tenant, creating one if needed.
func (s *Service) ensureFreePlan(tenantID uint64) (uint, error) {
	var plan plangate.VisitorPlan
	err := s.db.Where("tenant_id = ? AND status = 'active' AND (price = 0 OR billing_cycle = 'free')", tenantID).
		Order("id ASC").First(&plan).Error
	if err == nil {
		return plan.ID, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, err
	}
	slug := "free"
	var n int64
	s.db.Model(&plangate.VisitorPlan{}).Where("tenant_id = ? AND slug = ?", tenantID, slug).Count(&n)
	if n > 0 {
		slug = fmt.Sprintf("free-%d", time.Now().UnixNano())
	}
	now := time.Now()
	if err := s.db.Exec(`INSERT INTO visitor_plans (tenant_id, name, slug, price, currency, billing_cycle, tier_level, status, created_at, updated_at)
		VALUES (?, ?, ?, 0, 'CNY', 'free', 0, 'active', ?, ?)`, tenantID, "免费会员", slug, now, now).Error; err != nil {
		return 0, err
	}
	var id uint
	s.db.Raw(`SELECT id FROM visitor_plans WHERE tenant_id = ? AND slug = ? LIMIT 1`, tenantID, slug).Scan(&id)
	return id, nil
}

func randomPasswordHash() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(hex.EncodeToString(buf)), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func (s *Service) upsertMember(tenantID uint64, email, username, displayName string) (uint64, bool, error) {
	var existing struct {
		ID       uint64 `gorm:"column:id"`
		Username string `gorm:"column:username"`
	}
	if err := s.db.Raw(`SELECT id, username FROM users WHERE email = ? AND deleted_at IS NULL LIMIT 1`, email).Scan(&existing).Error; err != nil {
		return 0, false, err
	}
	if existing.ID > 0 {
		// Never mutate an existing platform account from a tenant's CSV import;
		// only link the existing user as a member of this tenant.
		return existing.ID, false, nil
	}

	uname := strings.TrimSpace(username)
	if uname == "" {
		uname = strings.Split(email, "@")[0]
	}
	uname = s.uniqueUsername(uname)
	pw, err := randomPasswordHash()
	if err != nil {
		return 0, false, err
	}
	u := uuid.New().String()
	now := time.Now()
	if err := s.db.Exec(`INSERT INTO users (uuid, username, email, password, display_name, status, is_creator, token_version, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 'active', FALSE, 0, ?, ?)`,
		u, uname, email, pw, displayName, now, now).Error; err != nil {
		return 0, false, err
	}
	var id uint64
	s.db.Raw(`SELECT id FROM users WHERE uuid = ? LIMIT 1`, u).Scan(&id)
	return id, true, nil
}

func (s *Service) uniqueUsername(base string) string {
	base = strings.TrimSpace(strings.ToLower(base))
	if base == "" {
		base = "member"
	}
	candidate := base
	for i := 2; i < 10000; i++ {
		var n int64
		s.db.Table("users").Where("username = ?", candidate).Count(&n)
		if n == 0 {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%d", base, i)
	}
	return fmt.Sprintf("%s-%d", base, time.Now().UnixNano())
}

func (s *Service) ensureMemberSubscription(tenantID, userID uint64, planID uint) error {
	var n int64
	s.db.Table("visitor_subscriptions").
		Where("tenant_id = ? AND user_id = ? AND status IN ('active','trialing','grace_period','past_due')", tenantID, userID).
		Count(&n)
	if n > 0 {
		return nil
	}
	now := time.Now()
	return s.db.Exec(`INSERT INTO visitor_subscriptions (tenant_id, user_id, plan_id, status, started_at, source, created_at, updated_at)
		VALUES (?, ?, ?, 'active', ?, 'import', ?, ?)`, tenantID, userID, planID, now, now, now).Error
}

func (s *Service) ensureLabelAssignment(tenantID, userID uint64, name string) (int, error) {
	var label MemberLabel
	err := s.db.Where("tenant_id = ? AND name = ?", tenantID, name).First(&label).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		created, cErr := s.CreateLabel(tenantID, name, nil)
		if cErr != nil {
			return 0, cErr
		}
		label = *created
	} else if err != nil {
		return 0, err
	}
	var n int64
	s.db.Model(&MemberLabelAssignment{}).
		Where("tenant_id = ? AND user_id = ? AND label_id = ?", tenantID, userID, label.ID).Count(&n)
	if n > 0 {
		return 0, nil
	}
	if err := s.db.Create(&MemberLabelAssignment{TenantID: tenantID, UserID: userID, LabelID: label.ID}).Error; err != nil {
		return 0, err
	}
	return 1, nil
}

func (s *Service) setOptOut(tenantID, userID uint64, optedOut bool) {
	if optedOut {
		var pref MemberNewsletterPref
		if err := s.db.Where("tenant_id = ? AND user_id = ?", tenantID, userID).First(&pref).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			s.db.Create(&MemberNewsletterPref{TenantID: tenantID, UserID: userID, OptedOut: true})
		} else if err == nil {
			s.db.Model(&pref).Update("opted_out", true)
		}
	} else {
		s.db.Where("tenant_id = ? AND user_id = ?", tenantID, userID).Delete(&MemberNewsletterPref{})
	}
}

// ExportMembersCSV writes the member directory as CSV.
func (s *Service) ExportMembersCSV(tenantID uint64, w io.Writer) error {
	type row struct {
		UserID      uint64     `gorm:"column:user_id"`
		Username    string     `gorm:"column:username"`
		Email       string     `gorm:"column:email"`
		DisplayName string     `gorm:"column:display_name"`
		SubStatus   string     `gorm:"column:sub_status"`
		PlanName    string     `gorm:"column:plan_name"`
		ExpiresAt   *time.Time `gorm:"column:expires_at"`
		OptedOut    bool       `gorm:"column:opted_out"`
	}
	var rows []row
	err := s.db.Raw(`
		SELECT u.id AS user_id, u.username, u.email, COALESCE(u.display_name,'') AS display_name,
		       COALESCE(vs.status,'') AS sub_status, COALESCE(vp.name,'') AS plan_name, vs.expires_at,
		       COALESCE(p.opted_out, FALSE) AS opted_out
		  FROM users u
		  LEFT JOIN visitor_subscriptions vs ON vs.id = (
		      SELECT MAX(x.id) FROM visitor_subscriptions x WHERE x.tenant_id = ? AND x.user_id = u.id)
		  LEFT JOIN visitor_plans vp ON vp.id = vs.plan_id
		  LEFT JOIN member_newsletter_prefs p ON p.tenant_id = ? AND p.user_id = u.id
		 WHERE u.deleted_at IS NULL
		   AND EXISTS (SELECT 1 FROM visitor_subscriptions vs2 WHERE vs2.tenant_id = ? AND vs2.user_id = u.id)
		 ORDER BY u.id ASC`, tenantID, tenantID, tenantID).Scan(&rows).Error
	if err != nil {
		return err
	}
	// Labels map.
	ids := make([]uint64, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.UserID)
	}
	type lr struct {
		UserID uint64 `gorm:"column:user_id"`
		Name   string `gorm:"column:name"`
	}
	var lrows []lr
	if len(ids) > 0 {
		s.db.Raw(`SELECT a.user_id, l.name FROM member_label_assignments a
			JOIN member_labels l ON l.id = a.label_id
			WHERE a.tenant_id = ? AND a.user_id IN ?`, tenantID, ids).Scan(&lrows)
	}
	labels := map[uint64][]string{}
	for _, l := range lrows {
		labels[l.UserID] = append(labels[l.UserID], l.Name)
	}

	cw := csv.NewWriter(w)
	defer cw.Flush()
	if err := cw.Write([]string{"email", "username", "display_name", "subscription_status", "plan_name", "expires_at", "labels", "newsletter_opted_out"}); err != nil {
		return err
	}
	for _, r := range rows {
		exp := ""
		if r.ExpiresAt != nil {
			exp = r.ExpiresAt.Format(time.RFC3339)
		}
		if err := cw.Write([]string{
			r.Email, r.Username, r.DisplayName, r.SubStatus, r.PlanName, exp,
			strings.Join(labels[r.UserID], ";"),
			strconv.FormatBool(r.OptedOut),
		}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// ── Segments ────────────────────────────────────────────────────────────────

type segmentRules struct {
	Match        string   `json:"match"` // all | any
	Statuses     []string `json:"statuses"`
	PlanIDs      []uint   `json:"plan_ids"`
	TierLevelMin *uint    `json:"tier_level_min"`
	LabelIDs     []uint   `json:"label_ids"`
	HasPurchase  *bool    `json:"has_purchase"`
}

func validStatus(v string) bool {
	switch v {
	case "active", "trialing", "grace_period", "past_due", "canceled", "expired":
		return true
	}
	return false
}

// segmentConditions converts segment rules into a SQL condition + args.
func segmentConditions(rulesJSON string) (string, []interface{}, error) {
	if strings.TrimSpace(rulesJSON) == "" {
		return "", nil, nil
	}
	var rules segmentRules
	if err := json.Unmarshal([]byte(rulesJSON), &rules); err != nil {
		return "", nil, errors.New("invalid segment rules")
	}
	match := strings.ToLower(strings.TrimSpace(rules.Match))
	if match != "any" {
		match = "all"
	}
	var conds []string
	var args []interface{}
	if len(rules.Statuses) > 0 {
		statuses := make([]string, 0, len(rules.Statuses))
		for _, v := range rules.Statuses {
			if validStatus(v) {
				statuses = append(statuses, v)
			}
		}
		if len(statuses) > 0 {
			conds = append(conds, "vs.status IN ?")
			args = append(args, statuses)
		}
	}
	if len(rules.PlanIDs) > 0 {
		conds = append(conds, "vs.plan_id IN ?")
		args = append(args, rules.PlanIDs)
	}
	if rules.TierLevelMin != nil {
		conds = append(conds, "EXISTS (SELECT 1 FROM visitor_plans vpx WHERE vpx.id = vs.plan_id AND vpx.tier_level >= ?)")
		args = append(args, *rules.TierLevelMin)
	}
	if len(rules.LabelIDs) > 0 {
		conds = append(conds, "EXISTS (SELECT 1 FROM member_label_assignments a WHERE a.tenant_id = vs.tenant_id AND a.user_id = vs.user_id AND a.label_id IN ?)")
		args = append(args, rules.LabelIDs)
	}
	if rules.HasPurchase != nil {
		if *rules.HasPurchase {
			conds = append(conds, "EXISTS (SELECT 1 FROM content_purchases cp WHERE cp.tenant_id = vs.tenant_id AND cp.user_id = vs.user_id AND cp.status = 'completed')")
		} else {
			conds = append(conds, "NOT EXISTS (SELECT 1 FROM content_purchases cp WHERE cp.tenant_id = vs.tenant_id AND cp.user_id = vs.user_id AND cp.status = 'completed')")
		}
	}
	if len(conds) == 0 {
		return "", nil, nil
	}
	joiner := " AND "
	if match == "any" {
		joiner = " OR "
	}
	return strings.Join(conds, joiner), args, nil
}

func (s *Service) ListSegments(tenantID uint64) ([]MemberSegmentView, error) {
	var rows []MemberSegment
	if err := s.db.Where("tenant_id = ?", tenantID).Order("name ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]MemberSegmentView, 0, len(rows))
	for _, r := range rows {
		rules := json.RawMessage(r.RulesJSON)
		if len(rules) == 0 {
			rules = json.RawMessage("{}")
		}
		out = append(out, MemberSegmentView{ID: r.ID, Name: r.Name, Slug: r.Slug, Rules: rules, CreatedAt: r.CreatedAt})
	}
	return out, nil
}

func (s *Service) CreateSegment(tenantID uint64, name string, rules json.RawMessage) (*MemberSegmentView, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("segment name is required")
	}
	if len(rules) == 0 {
		rules = json.RawMessage("{}")
	}
	var parsed segmentRules
	if err := json.Unmarshal(rules, &parsed); err != nil {
		return nil, errors.New("invalid segment rules")
	}
	// Validate conditions produce valid SQL early.
	if _, _, err := segmentConditions(string(rules)); err != nil {
		return nil, err
	}
	base := utils.Slugify(name)
	if base == "" {
		base = "segment"
	}
	slug := base
	for i := 2; i < 1000; i++ {
		var n int64
		s.db.Model(&MemberSegment{}).Where("tenant_id = ? AND slug = ?", tenantID, slug).Count(&n)
		if n == 0 {
			break
		}
		slug = fmt.Sprintf("%s-%d", base, i)
	}
	seg := &MemberSegment{TenantID: tenantID, Name: name, Slug: slug, RulesJSON: string(rules)}
	if err := s.db.Create(seg).Error; err != nil {
		return nil, err
	}
	return &MemberSegmentView{ID: seg.ID, Name: seg.Name, Slug: seg.Slug, Rules: json.RawMessage(seg.RulesJSON), CreatedAt: seg.CreatedAt}, nil
}

func (s *Service) DeleteSegment(tenantID, id uint64) error {
	return s.db.Where("tenant_id = ? AND id = ?", tenantID, id).Delete(&MemberSegment{}).Error
}

// ── Segment counts / editing ────────────────────────────────────────────────

func (s *Service) segmentCount(tenantID uint64, rulesJSON string) (int64, error) {
	cond, condArgs, err := segmentConditions(rulesJSON)
	if err != nil {
		return 0, err
	}
	q := `SELECT COUNT(DISTINCT vs.user_id)
		FROM visitor_subscriptions vs
		JOIN users u ON u.id = vs.user_id
		LEFT JOIN member_newsletter_prefs p ON p.tenant_id = vs.tenant_id AND p.user_id = vs.user_id
		WHERE vs.tenant_id = ? AND vs.status IN ('active','trialing','grace_period','past_due')
		  AND (p.opted_out IS NULL OR p.opted_out = FALSE)
		  AND u.deleted_at IS NULL AND u.email <> ''`
	args := []interface{}{tenantID}
	if cond != "" {
		q += " AND (" + cond + ")"
		args = append(args, condArgs...)
	}
	var count int64
	if err := s.db.Raw(q, args...).Scan(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// CountSegment returns the estimated audience size for a saved segment.
func (s *Service) CountSegment(tenantID, id uint64) (int64, error) {
	var seg MemberSegment
	if err := s.db.Where("tenant_id = ? AND id = ?", tenantID, id).First(&seg).Error; err != nil {
		return 0, err
	}
	return s.segmentCount(tenantID, seg.RulesJSON)
}

// PreviewSegment counts an unsaved rules JSON.
func (s *Service) PreviewSegment(tenantID uint64, rulesJSON string) (int64, error) {
	return s.segmentCount(tenantID, rulesJSON)
}

// UpdateSegment edits a saved segment's name/rules.
func (s *Service) UpdateSegment(tenantID, id uint64, name string, rules json.RawMessage) (*MemberSegmentView, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("segment name is required")
	}
	if len(rules) == 0 {
		rules = json.RawMessage("{}")
	}
	if _, _, err := segmentConditions(string(rules)); err != nil {
		return nil, err
	}
	res := s.db.Model(&MemberSegment{}).Where("tenant_id = ? AND id = ?", tenantID, id).
		Updates(map[string]interface{}{"name": name, "rules_json": string(rules)})
	if res.Error != nil {
		return nil, res.Error
	}
	var seg MemberSegment
	if err := s.db.Where("tenant_id = ? AND id = ?", tenantID, id).First(&seg).Error; err != nil {
		return nil, err
	}
	return &MemberSegmentView{ID: seg.ID, Name: seg.Name, Slug: seg.Slug, Rules: json.RawMessage(seg.RulesJSON), CreatedAt: seg.CreatedAt}, nil
}

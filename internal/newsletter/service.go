package newsletter

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"cms/pkg/mailer"
	"cms/pkg/utils"

	"gorm.io/gorm"
)

// Service implements member labels/segments and newsletters.
type Service struct {
	db      *gorm.DB
	sender  mailer.Sender
	secret  string
	baseURL string
}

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

func (s *Service) audience(tenantID uint64, audienceType string, labelID *uint64) ([]recipient, error) {
	q := `SELECT DISTINCT vs.user_id, u.email
		FROM visitor_subscriptions vs
		JOIN users u ON u.id = vs.user_id
		LEFT JOIN member_newsletter_prefs p ON p.tenant_id = vs.tenant_id AND p.user_id = vs.user_id
		WHERE vs.tenant_id = ? AND vs.status IN ('active','trialing','grace_period')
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

func (s *Service) CreateCampaign(tenantID, createdBy uint64, subject, bodyHTML, audienceType string, labelID *uint64) (*NewsletterCampaign, error) {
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
	recips, err := s.audience(tenantID, c.AudienceType, c.LabelID)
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
	var campaigns []NewsletterCampaign
	if err := s.db.Where("status = ?", "queued").Order("id ASC").Limit(10).Find(&campaigns).Error; err != nil {
		return 0, err
	}
	processed := 0
	for _, c := range campaigns {
		// Atomically claim the campaign so the scheduler and an immediate send
		// cannot both deliver the same newsletter.
		claim := s.db.Model(&NewsletterCampaign{}).
			Where("id = ? AND status = ?", c.ID, "queued").
			Update("status", "sending")
		if claim.Error != nil || claim.RowsAffected == 0 {
			continue
		}
		recips, err := s.audience(c.TenantID, c.AudienceType, c.LabelID)
		if err != nil {
			s.db.Model(&NewsletterCampaign{}).Where("id = ?", c.ID).Updates(map[string]interface{}{"status": "failed"})
			continue
		}
		sent, failed := 0, 0
		for _, r := range recips {
			var existing NewsletterDelivery
			if err := s.db.Where("campaign_id = ? AND user_id = ?", c.ID, r.UserID).First(&existing).Error; err == nil && existing.Status == "sent" {
				sent++
				continue
			}
			html := s.wrapEmail(c, r.UserID)
			sendErr := s.sender.Send(ctx, r.Email, c.Subject, html)
			now := time.Now()
			if sendErr != nil {
				failed++
				s.saveDelivery(c, r, "failed", sendErr.Error(), nil)
			} else {
				sent++
				s.saveDelivery(c, r, "sent", "", &now)
			}
		}
		status := "sent"
		if sent == 0 && failed > 0 {
			status = "failed"
		}
		now := time.Now()
		s.db.Model(&NewsletterCampaign{}).Where("id = ?", c.ID).Updates(map[string]interface{}{
			"status":       status,
			"sent_count":   sent,
			"failed_count": failed,
			"sent_at":      now,
		})
		processed++
	}
	return processed, nil
}

func (s *Service) saveDelivery(c NewsletterCampaign, r recipient, status, errMsg string, sentAt *time.Time) {
	var d NewsletterDelivery
	fields := map[string]interface{}{
		"campaign_id": c.ID,
		"tenant_id":   c.TenantID,
		"user_id":     r.UserID,
		"email":       r.Email,
		"status":      status,
		"sent_at":     sentAt,
	}
	if errMsg != "" {
		fields["error"] = errMsg
	}
	if err := s.db.Where("campaign_id = ? AND user_id = ?", c.ID, r.UserID).First(&d).Error; err != nil {
		s.db.Create(&NewsletterDelivery{
			CampaignID: c.ID, TenantID: c.TenantID, UserID: r.UserID, Email: r.Email,
			Status: status, Error: nilIfEmpty(errMsg), SentAt: sentAt,
		})
		return
	}
	s.db.Model(&d).Updates(fields)
}

func nilIfEmpty(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

func (s *Service) wrapEmail(c NewsletterCampaign, userID uint64) string {
	unsub := s.baseURL + "/api/v1/newsletters/unsubscribe?token=" + s.UnsubscribeToken(c.TenantID, userID)
	return c.BodyHTML + fmt.Sprintf(
		`<hr style="margin:32px 0;border:none;border-top:1px solid #eee"><p style="font-size:12px;color:#888">不想再收到此类邮件？<a href="%s">退订</a></p>`,
		unsub)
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
	return s.db.Model(&pref).Update("opted_out", true).Error
}

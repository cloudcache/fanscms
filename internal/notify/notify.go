// Package notify sends member lifecycle emails (subscription/trial/refund/payment)
// through the configured transactional mail transport (SMTP or Resend).
package notify

import (
	"context"
	"fmt"
	"html"
	"log"
	"time"

	"cms/pkg/mailer"

	"gorm.io/gorm"
)

// Notifier sends best-effort lifecycle emails. A nil/disabled notifier is a no-op.
type Notifier struct {
	db      *gorm.DB
	sender  mailer.Sender
	baseURL string
}

// New builds a Notifier.
func New(db *gorm.DB, sender mailer.Sender, baseURL string) *Notifier {
	return &Notifier{db: db, sender: sender, baseURL: baseURL}
}

func (n *Notifier) enabled() bool {
	return n != nil && n.db != nil && n.sender != nil && n.sender.Enabled()
}

type member struct {
	Email       string `gorm:"column:email"`
	DisplayName string `gorm:"column:display_name"`
	Username    string `gorm:"column:username"`
}

func (n *Notifier) member(userID uint64) (member, bool) {
	if !n.enabled() || userID == 0 {
		return member{}, false
	}
	var m member
	if err := n.db.Table("users").
		Select("email, COALESCE(display_name,'') AS display_name, username").
		Where("id = ?", userID).Scan(&m).Error; err != nil || m.Email == "" {
		return member{}, false
	}
	return m, true
}

func (n *Notifier) tenantName(tenantID uint64) string {
	if !n.enabled() || tenantID == 0 {
		return ""
	}
	var name string
	n.db.Table("tenants").Select("name").Where("id = ?", tenantID).Scan(&name)
	return name
}

func (n *Notifier) send(ctx context.Context, userID uint64, subject, body string) {
	m, ok := n.member(userID)
	if !ok {
		return
	}
	htmlBody := fmt.Sprintf(`<div style="max-width:520px;margin:24px auto;font-family:-apple-system,Segoe UI,Roboto,Helvetica,Arial,sans-serif;color:#222">%s</div>`, body)
	if err := n.sender.Send(ctx, m.Email, subject, htmlBody); err != nil {
		log.Printf("[notify] send to user %d failed: %v", userID, err)
	}
}

func accountLink(base string) string {
	if base == "" {
		return ""
	}
	return fmt.Sprintf(`<p style="margin-top:20px"><a href="%s/_cms/account/subscriptions">查看我的订阅</a></p>`, html.EscapeString(base))
}

func fmtTime(t *time.Time) string {
	if t == nil {
		return "长期有效"
	}
	return t.Format("2006-01-02 15:04")
}

// SubscriptionActivated notifies a member that a paid/free subscription is active.
func (n *Notifier) SubscriptionActivated(ctx context.Context, userID, tenantID uint64, planName string, expiresAt *time.Time) {
	site := n.tenantName(tenantID)
	n.send(ctx, userID, "订阅成功", fmt.Sprintf(
		`<h2 style="margin:0 0 10px;font-size:18px">订阅成功</h2><p>你已订阅 <strong>%s</strong> 的套餐 <strong>%s</strong>。</p><p>有效期至：%s</p>%s`,
		html.EscapeString(site), html.EscapeString(planName), fmtTime(expiresAt), accountLink(n.baseURL)))
}

// TrialStarted notifies a member that a trial has begun.
func (n *Notifier) TrialStarted(ctx context.Context, userID, tenantID uint64, planName string, trialEnd *time.Time) {
	site := n.tenantName(tenantID)
	n.send(ctx, userID, "免费试用已开始", fmt.Sprintf(
		`<h2 style="margin:0 0 10px;font-size:18px">免费试用已开始</h2><p>你已开始试用 <strong>%s</strong> 的套餐 <strong>%s</strong>。</p><p>试用到期：%s</p><p>试用结束后可前往站点订阅以继续访问。</p>%s`,
		html.EscapeString(site), html.EscapeString(planName), fmtTime(trialEnd), accountLink(n.baseURL)))
}

// SubscriptionCanceled notifies a member of cancellation (immediate or period end).
func (n *Notifier) SubscriptionCanceled(ctx context.Context, userID, tenantID uint64, planName string, accessUntil *time.Time) {
	site := n.tenantName(tenantID)
	tail := "订阅已取消。"
	if accessUntil != nil {
		tail = fmt.Sprintf("订阅将在 %s 到期后失效，到期前仍可正常访问。", fmtTime(accessUntil))
	}
	n.send(ctx, userID, "订阅已取消", fmt.Sprintf(
		`<h2 style="margin:0 0 10px;font-size:18px">订阅已取消</h2><p><strong>%s</strong> 的套餐 <strong>%s</strong> 已取消。</p><p>%s</p>%s`,
		html.EscapeString(site), html.EscapeString(planName), tail, accountLink(n.baseURL)))
}

// SubscriptionResumed notifies a member that period-end cancellation was reversed.
func (n *Notifier) SubscriptionResumed(ctx context.Context, userID, tenantID uint64, planName string, expiresAt *time.Time) {
	site := n.tenantName(tenantID)
	n.send(ctx, userID, "订阅已恢复", fmt.Sprintf(
		`<h2 style="margin:0 0 10px;font-size:18px">订阅已恢复</h2><p><strong>%s</strong> 的套餐 <strong>%s</strong> 已恢复，有效期至 %s。</p>%s`,
		html.EscapeString(site), html.EscapeString(planName), fmtTime(expiresAt), accountLink(n.baseURL)))
}

// RenewalReminder reminds a member that their subscription is about to expire.
func (n *Notifier) RenewalReminder(ctx context.Context, userID, tenantID uint64, planName string, expiresAt time.Time) {
	site := n.tenantName(tenantID)
	n.send(ctx, userID, "订阅即将到期", fmt.Sprintf(
		`<h2 style="margin:0 0 10px;font-size:18px">订阅即将到期</h2><p>你在 <strong>%s</strong> 的套餐 <strong>%s</strong> 将于 %s 到期。</p><p>如需继续访问，请前往站点续订。</p>%s`,
		html.EscapeString(site), html.EscapeString(planName), expiresAt.Format("2006-01-02 15:04"), accountLink(n.baseURL)))
}

// PaymentFailed notifies a member that an order payment failed.
func (n *Notifier) PaymentFailed(ctx context.Context, userID uint64, orderNo string) {
	n.send(ctx, userID, "支付失败", fmt.Sprintf(
		`<h2 style="margin:0 0 10px;font-size:18px">支付失败</h2><p>订单 <strong>%s</strong> 的支付未完成，订阅/购买尚未生效。请重试支付。</p>%s`,
		html.EscapeString(orderNo), accountLink(n.baseURL)))
}

// Refunded notifies a member that an order was refunded.
func (n *Notifier) Refunded(ctx context.Context, userID uint64, orderNo string, amountMinor int64, currency string) {
	n.send(ctx, userID, "退款已完成", fmt.Sprintf(
		`<h2 style="margin:0 0 10px;font-size:18px">退款已完成</h2><p>订单 <strong>%s</strong> 已退款，金额 %s %d（最小货币单位）。相关权益已收回。</p>%s`,
		html.EscapeString(orderNo), html.EscapeString(currency), amountMinor, accountLink(n.baseURL)))
}

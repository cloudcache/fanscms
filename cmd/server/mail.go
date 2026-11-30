package main

import (
	"context"
	"fmt"
	"html"

	"cms/internal/collab"
	"cms/pkg/mailer"
)

// collabMailerOrNil returns a collab.Mailer backed by SMTP, or nil interface when
// SMTP is disabled (so collab keeps its own log fallback — a typed nil would not).
func collabMailerOrNil(m *mailer.SMTPMailer) collab.Mailer {
	if m == nil || !m.Enabled() {
		return nil
	}
	return collabMailer{m: m}
}

// authMailer adapts the SMTP mailer to auth.Mailer (password reset).
type authMailer struct{ m *mailer.SMTPMailer }

func (a authMailer) SendPasswordReset(ctx context.Context, toEmail, resetURL string) error {
	return a.m.Send(ctx, toEmail, "重置您的密码", passwordResetHTML(resetURL))
}

func (a authMailer) SendEmailVerification(ctx context.Context, toEmail, verifyURL string) error {
	return a.m.Send(ctx, toEmail, "验证您的邮箱", emailVerificationHTML(verifyURL))
}

func (a authMailer) SendMagicLink(ctx context.Context, toEmail, loginURL string) error {
	return a.m.Send(ctx, toEmail, "登录您的账号", magicLinkHTML(loginURL))
}

// collabMailer adapts the SMTP mailer to collab.Mailer (collaborator invites).
type collabMailer struct{ m *mailer.SMTPMailer }

func (c collabMailer) SendCollabInvite(ctx context.Context, toEmail, acceptURL, siteName string) error {
	return c.m.Send(ctx, toEmail, "协作邀请 · "+siteName, collabInviteHTML(siteName, acceptURL))
}

func emailShell(bodyHTML string) string {
	return `<!doctype html><html><body style="margin:0;background:#f5f6f8;font-family:-apple-system,Segoe UI,Roboto,Helvetica,Arial,sans-serif">` +
		`<div style="max-width:480px;margin:32px auto;background:#fff;border-radius:12px;padding:28px 32px;color:#1f2430">` +
		bodyHTML +
		`<p style="margin-top:28px;color:#8a92a6;font-size:12px">若非你本人操作，请忽略此邮件。</p>` +
		`</div></body></html>`
}

func button(url, label string) string {
	return fmt.Sprintf(`<p style="margin:24px 0"><a href="%s" style="display:inline-block;background:#2b6cf6;color:#fff;text-decoration:none;padding:11px 22px;border-radius:8px;font-weight:600">%s</a></p>`+
		`<p style="color:#8a92a6;font-size:12px;word-break:break-all">或复制链接：%s</p>`, html.EscapeString(url), label, html.EscapeString(url))
}

func emailVerificationHTML(verifyURL string) string {
	return emailShell(`<h2 style="margin:0 0 12px;font-size:18px">验证邮箱</h2>` +
		`<p style="line-height:1.6;color:#4a5568">欢迎！点击下面的按钮验证你的邮箱地址以激活账户功能，链接有效期 24 小时。</p>` +
		button(verifyURL, "验证邮箱"))
}

func passwordResetHTML(resetURL string) string {
	return emailShell(`<h2 style="margin:0 0 12px;font-size:18px">重置密码</h2>` +
		`<p style="line-height:1.6;color:#4a5568">我们收到了重置你账号密码的请求。点击下面的按钮设置新密码，链接有效期 1 小时。</p>` +
		button(resetURL, "重置密码"))
}

func magicLinkHTML(loginURL string) string {
	return emailShell(`<h2 style="margin:0 0 12px;font-size:18px">免密登录</h2>` +
		`<p style="line-height:1.6;color:#4a5568">点击下面的按钮登录你的账号，链接 15 分钟内有效且只能使用一次。</p>` +
		button(loginURL, "登录"))
}

func collabInviteHTML(siteName, acceptURL string) string {
	return emailShell(fmt.Sprintf(`<h2 style="margin:0 0 12px;font-size:18px">协作邀请</h2>`+
		`<p style="line-height:1.6;color:#4a5568">你被邀请加入站点 <strong>%s</strong> 进行协作。点击下面的按钮接受邀请（需使用被邀请的邮箱登录/注册）。</p>`,
		html.EscapeString(siteName)) +
		button(acceptURL, "接受邀请"))
}

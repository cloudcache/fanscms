package tenant

import (
	"fmt"

	"cms/pkg/response"

	"github.com/gin-gonic/gin"
)

// Git-sync binding handlers (creator-facing). Configure a remote repo + webhook so
// `git push` triggers a build. Owner-scoped: getTenant resolves the caller's own
// site, and the routes are gated by action.git.config (granted to creator).

// GetGitConfig handles GET /creator/site/git.
func (h *Handler) GetGitConfig(c *gin.Context) {
	t, ok := h.getTenant(c)
	if !ok {
		return
	}
	cfg, err := h.service.GetGitConfig(c.Request.Context(), t.ID)
	if err != nil {
		response.InternalError(c, "获取 Git 配置失败")
		return
	}
	response.Success(c, gin.H{
		"repo_url":       cfg.RepoURL,
		"branch":         cfg.Branch,
		"sync_enabled":   cfg.SyncEnabled,
		"has_secret":     cfg.WebhookSecret != nil && *cfg.WebhookSecret != "",
		"last_synced_at": cfg.LastSyncedAt,
		"last_commit":    cfg.LastCommit,
		"webhook_url":    h.gitWebhookURL(t.ID),
	})
}

// UpdateGitConfig handles PUT /creator/site/git.
func (h *Handler) UpdateGitConfig(c *gin.Context) {
	t, ok := h.getTenant(c)
	if !ok {
		return
	}
	var req struct {
		RepoURL     string `json:"repo_url"`
		Branch      string `json:"branch"`
		SyncEnabled bool   `json:"sync_enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数校验失败: "+err.Error())
		return
	}
	if err := h.service.SaveGitConfig(c.Request.Context(), t.ID, req.RepoURL, req.Branch, req.SyncEnabled); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, nil)
}

// RotateGitSecret handles POST /creator/site/git/secret. Returns the raw secret once.
func (h *Handler) RotateGitSecret(c *gin.Context) {
	t, ok := h.getTenant(c)
	if !ok {
		return
	}
	secret, err := h.service.RotateGitWebhookSecret(c.Request.Context(), t.ID)
	if err != nil {
		response.InternalError(c, "生成 Webhook 密钥失败")
		return
	}
	response.Success(c, gin.H{
		"webhook_secret": secret,
		"webhook_url":    h.gitWebhookURL(t.ID),
	})
}

// gitWebhookURL builds the push-webhook URL the creator pastes into GitHub/GitLab.
func (h *Handler) gitWebhookURL(tenantID uint64) string {
	scheme, dom := "https", h.platformDomain
	if dom == "" {
		scheme, dom = "http", "localhost:8080"
	} else if dom == "localhost" {
		scheme, dom = "http", "localhost:8080"
	}
	return fmt.Sprintf("%s://%s/api/v1/webhooks/git?tenant_id=%d", scheme, dom, tenantID)
}

package build

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"strconv"
	"strings"

	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// WebhookHandler handles git push webhooks.
type WebhookHandler struct {
	db        *gorm.DB
	publisher *BuildPublisher
}

// NewWebhookHandler creates a new WebhookHandler.
func NewWebhookHandler(db *gorm.DB, publisher *BuildPublisher) *WebhookHandler {
	return &WebhookHandler{db: db, publisher: publisher}
}

// RegisterRoutes registers webhook routes (public, no auth).
func (h *WebhookHandler) RegisterRoutes(public *gin.RouterGroup) {
	public.POST("/webhooks/git", h.HandleGitPush)
}

// HandleGitPush handles POST /api/v1/webhooks/git?tenant_id=42
func (h *WebhookHandler) HandleGitPush(c *gin.Context) {
	tenantIDStr := c.Query("tenant_id")
	if tenantIDStr == "" {
		response.BadRequest(c, "missing tenant_id")
		return
	}
	tenantID, _ := strconv.ParseUint(tenantIDStr, 10, 64)

	// Load git config from tenant_git_config (canonical; split out of tenants in
	// migration 022). The previous query read dropped tenants.git_* columns.
	var tenant struct {
		ID               uint64 `gorm:"column:tenant_id"`
		GitWebhookSecret string `gorm:"column:webhook_secret"`
		GitBranch        string `gorm:"column:branch"`
		GitRepoURL       string `gorm:"column:repo_url"`
	}
	if err := h.db.Table("tenant_git_config AS g").
		Select("g.tenant_id, g.webhook_secret, g.branch, g.repo_url").
		Joins("JOIN tenants t ON t.id = g.tenant_id AND t.deleted_at IS NULL").
		Where("g.tenant_id = ? AND g.sync_enabled = ?", tenantID, true).
		Scan(&tenant).Error; err != nil || tenant.ID == 0 {
		response.NotFound(c, "tenant not found or git not enabled")
		return
	}

	// Read body
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		response.BadRequest(c, "cannot read body")
		return
	}

	// Verify signature
	if !h.verifySignature(c, tenant.GitWebhookSecret, body) {
		response.Unauthorized(c, "invalid signature")
		return
	}

	// Parse payload to get ref/branch
	var payload struct {
		Ref   string `json:"ref"`
		After string `json:"after"`
	}
	json.Unmarshal(body, &payload)

	// Check if push is to the target branch
	targetBranch := tenant.GitBranch
	if targetBranch == "" {
		targetBranch = "main"
	}
	if payload.Ref != "" && payload.Ref != "refs/heads/"+targetBranch {
		c.JSON(200, gin.H{"status": "ignored", "reason": "not target branch"})
		return
	}

	// Publish build
	jobID, pubErr := h.publisher.PublishBuild(c.Request.Context(), tenantID, "git_push",
		WithGitRemote(tenant.GitRepoURL, targetBranch),
		WithCommitHash(payload.After),
	)
	if pubErr != nil {
		response.InternalError(c, "failed to queue build: "+pubErr.Error())
		return
	}

	c.JSON(200, gin.H{"status": "build_queued", "build_job_id": jobID})
}

func (h *WebhookHandler) verifySignature(c *gin.Context, secret string, body []byte) bool {
	// Fail closed: an unset secret must NEVER accept unsigned pushes. Sync can only
	// be enabled after a secret is generated (SaveGitConfig enforces this), so this
	// is defense-in-depth against an empty secret slipping through.
	if secret == "" {
		return false
	}

	// GitHub: X-Hub-Signature-256 = sha256=...
	if sig := c.GetHeader("X-Hub-Signature-256"); sig != "" {
		return verifyHMAC(secret, body, strings.TrimPrefix(sig, "sha256="))
	}

	// GitLab: X-Gitlab-Token = secret
	if token := c.GetHeader("X-Gitlab-Token"); token != "" {
		return token == secret
	}

	// Gitea: X-Gitea-Signature = sha256 HMAC
	if sig := c.GetHeader("X-Gitea-Signature"); sig != "" {
		return verifyHMAC(secret, body, sig)
	}

	return false
}

func verifyHMAC(secret string, body []byte, signature string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

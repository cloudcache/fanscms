package render

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BuildRequest represents a static build trigger.
type BuildRequest struct {
	ContentIDs  []uint64 `json:"content_ids"`
	FullRebuild bool     `json:"full_rebuild"`
}

// CachePurgeRequest represents a cache purge trigger.
type CachePurgeRequest struct {
	Keys     []string `json:"keys"`
	PurgeAll bool     `json:"purge_all"`
}

type RenderHandler struct {
	internalKey string
	db          *gorm.DB
	ssgConfig   *SSGConfig
}

func NewRenderHandler(internalKey string, db *gorm.DB, ssgConfig *SSGConfig) *RenderHandler {
	return &RenderHandler{
		internalKey: internalKey,
		db:          db,
		ssgConfig:   ssgConfig,
	}
}

// TriggerBuild handles POST /internal/build.
// It creates an SSGBuilder, launches the build asynchronously, and returns
// immediately with a build_id the caller can use for tracking.
func (h *RenderHandler) TriggerBuild(c *gin.Context) {
	if !h.verifyInternalKey(c) {
		return
	}

	var req BuildRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数格式无效")
		return
	}

	buildID := uuid.New().String()
	log.Printf("[render] build %s queued: content_ids=%v full_rebuild=%v", buildID, req.ContentIDs, req.FullRebuild)

	// Launch async build
	go func() {
		builder := NewSSGBuilder(h.db, h.ssgConfig)
		result, err := builder.Build(req)
		if err != nil {
			log.Printf("[render] build %s FAILED: %v", buildID, err)
			return
		}
		log.Printf("[render] build %s completed: %d pages in %v (errors: %d)",
			result.BuildID, result.PagesBuilt, result.Duration, len(result.Errors))
		for _, e := range result.Errors {
			log.Printf("[render] build %s warning: %s", result.BuildID, e)
		}
	}()

	response.Success(c, gin.H{
		"status":   "build_queued",
		"build_id": buildID,
	})
}

// CachePurge handles POST /internal/cache-purge
func (h *RenderHandler) CachePurge(c *gin.Context) {
	if !h.verifyInternalKey(c) {
		return
	}

	var req CachePurgeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数格式无效")
		return
	}

	// TODO: actual cache purge logic
	log.Printf("[render] cache purge: keys=%v purge_all=%v", req.Keys, req.PurgeAll)

	response.Success(c, gin.H{"status": "purge_queued"})
}

func (h *RenderHandler) verifyInternalKey(c *gin.Context) bool {
	key := c.GetHeader("X-Internal-Key")
	if key == "" || key != h.internalKey {
		response.Error(c, http.StatusUnauthorized, 40101, "内部密钥无效")
		c.Abort()
		return false
	}
	return true
}

// Placeholder functions for marshaling
var _ = json.Marshal
var _ = fmt.Sprint

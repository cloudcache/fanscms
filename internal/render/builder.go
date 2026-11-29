package render

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cms/pkg/response"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// BuildRequest represents a static build trigger.
type BuildRequest struct {
	ContentIDs  []uint64 `json:"content_ids"`
	FullRebuild bool     `json:"full_rebuild"`
	TenantID    uint64   `json:"tenant_id"` // 0 = main site, >0 = specific tenant
}

// CachePurgeRequest represents a cache purge trigger.
type CachePurgeRequest struct {
	Keys     []string `json:"keys"`
	PurgeAll bool     `json:"purge_all"`
}

// ──────────────────────────────────────────────────────
// Build Scheduler — per-tenant concurrency + isolation
// ──────────────────────────────────────────────────────

const (
	// MaxConcurrentBuilds limits total simultaneous SSG builds.
	MaxConcurrentBuilds = 4
	// BuildTimeout is the max time a single tenant build may run.
	BuildTimeout = 5 * time.Minute
	// MainSiteBuildTimeout is longer for full-site rebuilds.
	MainSiteBuildTimeout = 15 * time.Minute
)

// BuildScheduler manages build concurrency with per-tenant dedup.
type BuildScheduler struct {
	mu        sync.Mutex
	sem       chan struct{}   // concurrency semaphore
	inFlight  map[uint64]bool // tenant_id → currently building
	db        *gorm.DB
	ssgConfig *SSGConfig
}

// NewBuildScheduler creates a build scheduler.
func NewBuildScheduler(db *gorm.DB, ssgConfig *SSGConfig) *BuildScheduler {
	return &BuildScheduler{
		sem:       make(chan struct{}, MaxConcurrentBuilds),
		inFlight:  make(map[uint64]bool),
		db:        db,
		ssgConfig: ssgConfig,
	}
}

// global singleton (set in main.go via InitBuildScheduler)
var globalScheduler *BuildScheduler

// InitBuildScheduler initialises the global build scheduler.
func InitBuildScheduler(db *gorm.DB, ssgConfig *SSGConfig) {
	globalScheduler = NewBuildScheduler(db, ssgConfig)
}

// Enqueue submits a build request. If the same tenant already has a build
// in flight, the request is dropped (dedup). Returns the build ID.
func (s *BuildScheduler) Enqueue(req BuildRequest) (string, bool) {
	s.mu.Lock()
	tid := req.TenantID
	if s.inFlight[tid] {
		s.mu.Unlock()
		log.Printf("[render] build for tenant %d already in flight — skipped", tid)
		return "", false
	}
	s.inFlight[tid] = true
	s.mu.Unlock()

	buildID := uuid.New().String()
	log.Printf("[render] build %s enqueued: tenant_id=%d content_ids=%v full_rebuild=%v",
		buildID, req.TenantID, req.ContentIDs, req.FullRebuild)

	go s.runBuild(buildID, req)
	return buildID, true
}

// runBuild executes the build in a goroutine with panic recovery, timeout,
// and concurrency limiting.
func (s *BuildScheduler) runBuild(buildID string, req BuildRequest) {
	// Release in-flight slot when done
	defer func() {
		s.mu.Lock()
		delete(s.inFlight, req.TenantID)
		s.mu.Unlock()
	}()

	// Panic recovery — a tenant template crash must NEVER take down the process
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[render] build %s PANIC (tenant %d): %v — recovered, other builds unaffected",
				buildID, req.TenantID, r)
		}
	}()

	// Acquire concurrency slot (blocks if at max)
	s.sem <- struct{}{}
	defer func() { <-s.sem }()

	// Choose timeout
	timeout := BuildTimeout
	if req.TenantID == 0 {
		timeout = MainSiteBuildTimeout
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Build in a channel so we can select on ctx.Done()
	type buildResult struct {
		result *BuildResult
		err    error
	}
	ch := make(chan buildResult, 1)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				ch <- buildResult{err: fmt.Errorf("panic during build: %v", r)}
			}
		}()

		// Pre-load tenant config so SSGBuilder does not query the DB itself.
		cfg := *s.ssgConfig // shallow copy — safe to modify per-build fields
		if req.TenantID > 0 {
			tcfg, err := LoadTenantBuildConfig(s.db, req.TenantID)
			if err != nil {
				ch <- buildResult{err: fmt.Errorf("load tenant config: %w", err)}
				return
			}
			cfg.TenantCfg = tcfg
			// Explicitly propagate tenant ID so Build() detects manifest mode
			// even before reading req.TenantID (defensive: prevents legacy mode
			// if req.TenantID is somehow zero when NewSSGBuilder is called).
			cfg.TenantID = req.TenantID
			cfg.TenantSlug = tcfg.Slug
		}

		builder := NewSSGBuilder(s.db, &cfg)
		res, err := builder.Build(req)
		ch <- buildResult{result: res, err: err}
	}()

	select {
	case <-ctx.Done():
		log.Printf("[render] build %s TIMEOUT (tenant %d) after %v", buildID, req.TenantID, timeout)
	case br := <-ch:
		if br.err != nil {
			log.Printf("[render] build %s FAILED (tenant %d): %v", buildID, req.TenantID, br.err)
		} else {
			log.Printf("[render] build %s completed (tenant %d): %d pages in %v (errors: %d)",
				buildID, req.TenantID, br.result.PagesBuilt, br.result.Duration, len(br.result.Errors))
			for _, e := range br.result.Errors {
				log.Printf("[render] build %s warning: %s", buildID, e)
			}
		}
	}
}

// ──────────────────────────────────────────────────────
// HTTP Handlers
// ──────────────────────────────────────────────────────

type RenderHandler struct {
	internalKey string
	db          *gorm.DB
	ssgConfig   *SSGConfig
	scheduler   *BuildScheduler
}

func NewRenderHandler(internalKey string, db *gorm.DB, ssgConfig *SSGConfig) *RenderHandler {
	sched := NewBuildScheduler(db, ssgConfig)
	// Also set global scheduler for TriggerTenantBuild calls
	globalScheduler = sched
	return &RenderHandler{
		internalKey: internalKey,
		db:          db,
		ssgConfig:   ssgConfig,
		scheduler:   sched,
	}
}

// TriggerBuild handles POST /internal/build.
func (h *RenderHandler) TriggerBuild(c *gin.Context) {
	if !h.verifyInternalKey(c) {
		return
	}

	var req BuildRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数格式无效")
		return
	}

	buildID, ok := h.scheduler.Enqueue(req)
	if !ok {
		response.Success(c, gin.H{
			"status":  "build_deduped",
			"message": "该租户已有构建任务在执行中",
		})
		return
	}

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

	wants := func(key string) bool {
		if req.PurgeAll {
			return true
		}
		for _, k := range req.Keys {
			if k == key {
				return true
			}
		}
		return false
	}

	purged := make([]string, 0, 3)

	// Purge git remote cache used by pkg/gitrepo/remote.go
	if wants("git") {
		gitCacheDir := filepath.Join(os.TempDir(), "cms-git-cache")
		if err := os.RemoveAll(gitCacheDir); err != nil {
			response.InternalError(c, "清理 git 缓存失败: "+err.Error())
			return
		}
		purged = append(purged, "git")
	}

	// Purge stale staging/old dirs under output path.
	if wants("build_staging") {
		base := strings.TrimSpace(h.ssgConfig.OutputDir)
		if base != "" {
			entries, err := os.ReadDir(base)
			if err != nil && !os.IsNotExist(err) {
				response.InternalError(c, "读取输出目录失败: "+err.Error())
				return
			}
			for _, entry := range entries {
				if !entry.IsDir() {
					continue
				}
				name := entry.Name()
				if !strings.HasSuffix(name, ".staging") && !strings.HasSuffix(name, ".old") {
					continue
				}
				// Skip directories that may be part of an in-flight swap; only reclaim
				// ones idle for over an hour.
				if info, statErr := entry.Info(); statErr == nil && time.Since(info.ModTime()) < time.Hour {
					continue
				}
				if err := os.RemoveAll(filepath.Join(base, name)); err != nil {
					response.InternalError(c, "清理构建暂存目录失败: "+err.Error())
					return
				}
			}
		}
		purged = append(purged, "build_staging")
	}

	log.Printf("[render] cache purged: keys=%v (request keys=%v purge_all=%v)", purged, req.Keys, req.PurgeAll)
	response.Success(c, gin.H{"status": "purged", "keys": purged})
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

// TriggerTenantBuild queues an async build for a specific tenant.
// Called internally when a creator publishes or updates content.
// Uses the global scheduler for panic isolation, dedup, and concurrency control.
func TriggerTenantBuild(db *gorm.DB, ssgConfig *SSGConfig, tenantID uint64, contentIDs []uint64) {
	req := BuildRequest{
		TenantID:    tenantID,
		ContentIDs:  contentIDs,
		FullRebuild: len(contentIDs) == 0,
	}

	if globalScheduler != nil {
		globalScheduler.Enqueue(req)
		return
	}

	// Fallback if scheduler not initialised (should not happen in production)
	buildID := uuid.New().String()
	log.Printf("[render] tenant build %s (no scheduler, direct): tenant_id=%d", buildID, tenantID)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[render] tenant build %s PANIC: %v", buildID, r)
			}
		}()
		builder := NewSSGBuilder(db, ssgConfig)
		result, err := builder.Build(req)
		if err != nil {
			log.Printf("[render] tenant build %s FAILED: %v", buildID, err)
			return
		}
		log.Printf("[render] tenant build %s completed: %d pages in %v",
			buildID, result.PagesBuilt, result.Duration)
	}()
}

// Placeholder functions for marshaling
var _ = json.Marshal
var _ = fmt.Sprint

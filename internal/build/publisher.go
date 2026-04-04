package build

import (
	"cms/pkg/mq"
	"context"
	"fmt"
	"log"
	"time"

	"gorm.io/gorm"
)

// BuildPublisher is used by the API server to enqueue builds.
type BuildPublisher struct {
	db        *gorm.DB
	publisher *mq.Publisher
	enabled   bool // false = no-op (MQ not configured)
}

// NewBuildPublisher creates a BuildPublisher.
// If publisher is nil, it operates in disabled mode (logs only).
func NewBuildPublisher(db *gorm.DB, publisher *mq.Publisher) *BuildPublisher {
	return &BuildPublisher{
		db:        db,
		publisher: publisher,
		enabled:   publisher != nil,
	}
}

// PublishBuild creates a build_jobs record and publishes to RabbitMQ.
func (p *BuildPublisher) PublishBuild(ctx context.Context, tenantID uint64, reason string, opts ...BuildOption) (uint64, error) {
	o := &buildOptions{}
	for _, fn := range opts {
		fn(o)
	}

	priority := mq.PriorityForReason(reason)
	gitMode := "local"
	if o.gitRepoURL != nil && *o.gitRepoURL != "" {
		gitMode = "remote"
	}

	// Create build_jobs record
	job := &BuildJob{
		TenantID:    tenantID,
		Status:      StatusQueued,
		Priority:    priority,
		Reason:      reason,
		GitMode:     gitMode,
		CommitHash:  o.commitHash,
		GitRepoURL:  o.gitRepoURL,
		GitBranch:   o.gitBranch,
		FullRebuild: o.fullRebuild,
	}
	if o.contentIDs != nil {
		job.ContentIDs = UintSlice(o.contentIDs)
	}

	// Dedup: merge with existing pending job for same tenant
	var existing BuildJob
	err := p.db.Where("tenant_id = ? AND status = ?", tenantID, StatusQueued).First(&existing).Error
	if err == nil {
		// Merge content IDs
		merged := mergeContentIDs([]uint64(existing.ContentIDs), o.contentIDs)
		updates := map[string]interface{}{
			"content_ids": UintSlice(merged),
			"reason":      reason,
		}
		if o.commitHash != nil {
			updates["commit_hash"] = o.commitHash
		}
		if o.fullRebuild {
			updates["full_rebuild"] = true
			updates["content_ids"] = nil
		}
		p.db.Model(&existing).Updates(updates)
		job = &existing
		job.ContentIDs = UintSlice(merged)
		log.Printf("[build] merged build for tenant %d into job %d", tenantID, existing.ID)
	} else {
		if err := p.db.Create(job).Error; err != nil {
			return 0, fmt.Errorf("create build job: %w", err)
		}
	}

	if !p.enabled {
		log.Printf("[build] MQ disabled, build job %d created but not published", job.ID)
		return job.ID, nil
	}

	// Publish to MQ
	msg := &mq.BuildMessage{
		BuildJobID:  job.ID,
		TenantID:    tenantID,
		Priority:    priority,
		Reason:      reason,
		ContentIDs:  o.contentIDs,
		FullRebuild: o.fullRebuild,
		GitMode:     gitMode,
		CommitHash:  strOrEmpty(o.commitHash),
		GitRepoURL:  strOrEmpty(o.gitRepoURL),
		GitBranch:   strOrEmpty(o.gitBranch),
		MaxRetry:    3,
		EnqueuedAt:  time.Now(),
	}

	if err := p.publisher.Publish(ctx, msg); err != nil {
		// Mark as mq_failed for compensation
		p.db.Model(job).Update("status", StatusMQFailed)
		return job.ID, fmt.Errorf("publish to MQ: %w", err)
	}

	return job.ID, nil
}

// BuildOption configures a PublishBuild call.
type BuildOption func(*buildOptions)

type buildOptions struct {
	contentIDs  []uint64
	commitHash  *string
	fullRebuild bool
	gitRepoURL  *string
	gitBranch   *string
}

func WithContentIDs(ids []uint64) BuildOption {
	return func(o *buildOptions) { o.contentIDs = ids }
}

func WithCommitHash(hash string) BuildOption {
	return func(o *buildOptions) { o.commitHash = &hash }
}

func WithFullRebuild() BuildOption {
	return func(o *buildOptions) { o.fullRebuild = true }
}

func WithGitRemote(url, branch string) BuildOption {
	return func(o *buildOptions) {
		o.gitRepoURL = &url
		o.gitBranch = &branch
	}
}

func mergeContentIDs(existing, new []uint64) []uint64 {
	seen := make(map[uint64]bool)
	for _, id := range existing {
		seen[id] = true
	}
	merged := append([]uint64{}, existing...)
	for _, id := range new {
		if !seen[id] {
			merged = append(merged, id)
		}
	}
	return merged
}

func strOrEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

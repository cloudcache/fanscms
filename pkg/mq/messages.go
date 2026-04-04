package mq

import (
	"encoding/json"
	"time"
)

// BuildMessage is published by API Server, consumed by Build Worker.
type BuildMessage struct {
	BuildJobID  uint64   `json:"build_job_id"`
	TenantID    uint64   `json:"tenant_id"`
	Priority    uint8    `json:"priority"`
	Reason      string   `json:"reason"`
	ContentIDs  []uint64 `json:"content_ids"`
	FullRebuild bool     `json:"full_rebuild"`

	// Git source
	GitMode    string `json:"git_mode"`     // "local" | "remote"
	CommitHash string `json:"commit_hash"`  // local: commit to build
	GitRepoURL string `json:"git_repo_url"` // remote: clone URL
	GitBranch  string `json:"git_branch"`   // remote: branch
	GitRef     string `json:"git_ref"`      // remote: webhook ref

	// Retry
	RetryCount int `json:"retry_count"`
	MaxRetry   int `json:"max_retry"`

	EnqueuedAt time.Time `json:"enqueued_at"`
}

// BuildResultMessage is published by Build Worker for API Server to consume (optional).
type BuildResultMessage struct {
	BuildJobID uint64        `json:"build_job_id"`
	TenantID   uint64        `json:"tenant_id"`
	Status     string        `json:"status"` // success | failed
	PagesBuilt int           `json:"pages_built"`
	Duration   time.Duration `json:"duration"`
	ErrorLog   string        `json:"error_log"`
	CommitHash string        `json:"commit_hash"`
}

// PriorityForReason returns the build priority for a given reason.
func PriorityForReason(reason string) uint8 {
	switch reason {
	case "rollback":
		return 1
	case "publish":
		return 3
	case "template_edit", "theme_change", "git_push", "manual_sync":
		return 5
	case "full_rebuild", "scheduled_sync":
		return 8
	default:
		return 5
	}
}

// RoutingKeyForPriority returns the AMQP routing key based on priority.
func RoutingKeyForPriority(priority uint8) string {
	switch {
	case priority <= 3:
		return "build.high.task"
	case priority <= 7:
		return "build.normal.task"
	default:
		return "build.low.task"
	}
}

// QueueForPriority returns the queue name based on priority.
func QueueForPriority(priority uint8) string {
	switch {
	case priority <= 3:
		return QueueHigh
	case priority <= 7:
		return QueueNormal
	default:
		return QueueLow
	}
}

func (m *BuildMessage) Marshal() ([]byte, error) {
	return json.Marshal(m)
}

func UnmarshalBuildMessage(data []byte) (*BuildMessage, error) {
	var msg BuildMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

// AMQP topology constants
const (
	ExchangeName = "build.topic"
	QueueHigh    = "build.high"
	QueueNormal  = "build.normal"
	QueueLow     = "build.low"
	QueueDLX     = "build.dlx"
	QueueFailed  = "build.failed"

	ExchangeDLX = "build.dlx.exchange"
)

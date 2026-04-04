package mq

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildMessageMarshalRoundtrip(t *testing.T) {
	msg := &BuildMessage{
		BuildJobID:  42,
		TenantID:    7,
		Priority:    3,
		Reason:      "publish",
		ContentIDs:  []uint64{101, 102},
		FullRebuild: false,
		GitMode:     "local",
		CommitHash:  "abc123def456",
		RetryCount:  0,
		MaxRetry:    3,
		EnqueuedAt:  time.Now().Truncate(time.Second),
	}

	data, err := msg.Marshal()
	require.NoError(t, err)

	got, err := UnmarshalBuildMessage(data)
	require.NoError(t, err)

	assert.Equal(t, msg.BuildJobID, got.BuildJobID)
	assert.Equal(t, msg.TenantID, got.TenantID)
	assert.Equal(t, msg.Priority, got.Priority)
	assert.Equal(t, msg.Reason, got.Reason)
	assert.Equal(t, msg.ContentIDs, got.ContentIDs)
	assert.Equal(t, msg.GitMode, got.GitMode)
	assert.Equal(t, msg.CommitHash, got.CommitHash)
}

func TestBuildMessageNilContentIDs(t *testing.T) {
	msg := &BuildMessage{TenantID: 1, ContentIDs: nil}
	data, err := msg.Marshal()
	require.NoError(t, err)
	assert.Contains(t, string(data), `"content_ids":null`)

	got, err := UnmarshalBuildMessage(data)
	require.NoError(t, err)
	assert.Nil(t, got.ContentIDs)
}

func TestUnmarshalBadJSON(t *testing.T) {
	_, err := UnmarshalBuildMessage([]byte("not json"))
	assert.Error(t, err)
}

func TestPriorityForReason(t *testing.T) {
	tests := []struct {
		reason   string
		expected uint8
	}{
		{"rollback", 1},
		{"publish", 3},
		{"template_edit", 5},
		{"theme_change", 5},
		{"git_push", 5},
		{"manual_sync", 5},
		{"full_rebuild", 8},
		{"scheduled_sync", 8},
		{"unknown", 5},
	}
	for _, tt := range tests {
		t.Run(tt.reason, func(t *testing.T) {
			assert.Equal(t, tt.expected, PriorityForReason(tt.reason))
		})
	}
}

func TestRoutingKeyForPriority(t *testing.T) {
	tests := []struct {
		priority uint8
		expected string
	}{
		{1, "build.high.task"},
		{2, "build.high.task"},
		{3, "build.high.task"},
		{4, "build.normal.task"},
		{5, "build.normal.task"},
		{7, "build.normal.task"},
		{8, "build.low.task"},
		{9, "build.low.task"},
		{10, "build.low.task"},
	}
	for _, tt := range tests {
		t.Run(string(rune('0'+tt.priority)), func(t *testing.T) {
			assert.Equal(t, tt.expected, RoutingKeyForPriority(tt.priority))
		})
	}
}

func TestQueueForPriority(t *testing.T) {
	assert.Equal(t, QueueHigh, QueueForPriority(1))
	assert.Equal(t, QueueNormal, QueueForPriority(5))
	assert.Equal(t, QueueLow, QueueForPriority(8))
}

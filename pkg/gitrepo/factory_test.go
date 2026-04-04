package gitrepo

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewProvider_Local(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := TenantConfig{ID: 1, GitSyncEnabled: false}

	p, err := NewProvider(cfg, tmpDir)
	require.NoError(t, err)
	_, ok := p.(*LocalGitProvider)
	assert.True(t, ok, "should return LocalGitProvider")
}

func TestNewProvider_Remote(t *testing.T) {
	cfg := TenantConfig{
		ID:             1,
		GitSyncEnabled: true,
		GitRepoURL:     "git@github.com:alice/blog.git",
		GitBranch:      "main",
	}

	p, err := NewProvider(cfg, "")
	require.NoError(t, err)
	_, ok := p.(*RemoteGitProvider)
	assert.True(t, ok, "should return RemoteGitProvider")
}

func TestNewWritableProvider_Local(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := TenantConfig{ID: 1, GitSyncEnabled: false}

	p, err := NewWritableProvider(cfg, tmpDir)
	require.NoError(t, err)
	_, ok := p.(*LocalGitProvider)
	assert.True(t, ok)
}

func TestNewWritableProvider_RemoteReturnsError(t *testing.T) {
	cfg := TenantConfig{
		ID:             1,
		GitSyncEnabled: true,
		GitRepoURL:     "git@github.com:alice/blog.git",
	}

	_, err := NewWritableProvider(cfg, "")
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrExternalRepoReadOnly))
}

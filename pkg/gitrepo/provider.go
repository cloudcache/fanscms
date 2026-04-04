package gitrepo

import (
	"errors"
	"fmt"
	"time"
)

// ErrExternalRepoReadOnly is returned when trying to write to a remote git repo.
var ErrExternalRepoReadOnly = errors.New("external git repo is read-only; push changes via your git tool")

// GitProvider is the read-only interface for git operations.
// Both local and remote modes implement this.
type GitProvider interface {
	// Checkout exports the repo at a given commit to a temp directory.
	// Returns workDir path and a cleanup function. Caller must call cleanup.
	// Pass empty commitHash for HEAD.
	Checkout(commitHash string) (workDir string, cleanup func(), err error)

	// HeadCommit returns the latest commit hash.
	HeadCommit() (string, error)

	// GetFile returns file content at a specific commit.
	GetFile(commitHash, relPath string) ([]byte, error)

	// Log returns commit history for a file (or entire repo if relPath is empty).
	Log(relPath string, limit int) ([]CommitInfo, error)

	// Diff returns changed files between two commits.
	Diff(fromCommit, toCommit string) ([]DiffEntry, error)
}

// WritableGitProvider extends GitProvider with write operations.
// Only local mode implements this.
type WritableGitProvider interface {
	GitProvider

	// WriteFile writes content to a file and creates a commit.
	// Returns the new commit hash.
	WriteFile(relPath string, content []byte, author, message string) (commitHash string, err error)

	// DeleteFile deletes a file and creates a commit.
	DeleteFile(relPath string, author, message string) (commitHash string, err error)
}

// CommitInfo represents a git commit.
type CommitInfo struct {
	Hash      string    `json:"hash"`
	Author    string    `json:"author"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
}

// DiffEntry represents a changed file between two commits.
type DiffEntry struct {
	Path string `json:"path"`
	Type string `json:"type"` // "add" | "modify" | "delete"
}

// TenantConfig holds tenant git configuration for the factory.
type TenantConfig struct {
	ID             uint64
	GitSyncEnabled bool
	GitRepoURL     string
	GitBranch      string
	GitDeployKey   []byte // decrypted SSH private key
}

// NewProvider creates the appropriate GitProvider based on tenant config.
func NewProvider(cfg TenantConfig, repoBasePath string) (GitProvider, error) {
	if cfg.GitSyncEnabled && cfg.GitRepoURL != "" {
		return NewRemoteProvider(cfg)
	}
	return NewLocalProvider(repoBasePath, cfg.ID)
}

// NewWritableProvider creates a writable provider. Only works for local mode.
func NewWritableProvider(cfg TenantConfig, repoBasePath string) (WritableGitProvider, error) {
	if cfg.GitSyncEnabled && cfg.GitRepoURL != "" {
		return nil, fmt.Errorf("%w: tenant %d uses external git %s", ErrExternalRepoReadOnly, cfg.ID, cfg.GitRepoURL)
	}
	return NewLocalProvider(repoBasePath, cfg.ID)
}

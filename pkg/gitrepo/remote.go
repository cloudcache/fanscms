package gitrepo

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/transport/ssh"
)

// RemoteGitProvider works with external git repos (GitHub/GitLab/Gitea).
type RemoteGitProvider struct {
	tenantID  uint64
	repoURL   string
	branch    string
	deployKey []byte
	cacheDir  string
	mu        sync.Mutex
}

// NewRemoteProvider creates a provider for external git repos.
func NewRemoteProvider(cfg TenantConfig) (*RemoteGitProvider, error) {
	branch := cfg.GitBranch
	if branch == "" {
		branch = "main"
	}
	cacheDir := filepath.Join(os.TempDir(), "cms-git-cache", fmt.Sprintf("tenant-%d", cfg.ID))
	return &RemoteGitProvider{
		tenantID:  cfg.ID,
		repoURL:   cfg.GitRepoURL,
		branch:    branch,
		deployKey: cfg.GitDeployKey,
		cacheDir:  cacheDir,
	}, nil
}

func (p *RemoteGitProvider) sshAuth() *ssh.PublicKeys {
	if len(p.deployKey) == 0 {
		return nil
	}
	auth, err := ssh.NewPublicKeys("git", p.deployKey, "")
	if err != nil {
		return nil
	}
	return auth
}

func (p *RemoteGitProvider) ensureCache() (*git.Repository, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if repo, err := git.PlainOpen(p.cacheDir); err == nil {
		// Fetch latest
		err := repo.Fetch(&git.FetchOptions{
			Auth:  p.sshAuth(),
			Force: true,
		})
		if err != nil && err != git.NoErrAlreadyUpToDate {
			return nil, fmt.Errorf("fetch: %w", err)
		}
		return repo, nil
	}

	// Clone fresh
	os.MkdirAll(filepath.Dir(p.cacheDir), 0o755)
	repo, err := git.PlainClone(p.cacheDir, true, &git.CloneOptions{
		URL:  p.repoURL,
		Auth: p.sshAuth(),
	})
	if err != nil {
		return nil, fmt.Errorf("clone %s: %w", p.repoURL, err)
	}
	return repo, nil
}

func (p *RemoteGitProvider) Checkout(commitHash string) (string, func(), error) {
	cache, err := p.ensureCache()
	if err != nil {
		return "", nil, err
	}

	tmpDir, err := os.MkdirTemp("", fmt.Sprintf("build-remote-%d-*", p.tenantID))
	if err != nil {
		return "", nil, fmt.Errorf("mkdtemp: %w", err)
	}
	cleanup := func() { os.RemoveAll(tmpDir) }

	// Clone from local cache (fast, no network)
	cloned, err := git.PlainClone(tmpDir, false, &git.CloneOptions{
		URL: p.cacheDir,
	})
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("clone from cache: %w", err)
	}

	// Checkout specific commit or branch HEAD
	w, err := cloned.Worktree()
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("worktree: %w", err)
	}

	if commitHash != "" {
		err = w.Checkout(&git.CheckoutOptions{
			Hash: plumbing.NewHash(commitHash),
		})
	} else {
		// Use remote branch ref from cache
		ref, refErr := cache.Reference(plumbing.NewRemoteReferenceName("origin", p.branch), true)
		if refErr != nil {
			cleanup()
			return "", nil, fmt.Errorf("resolve branch %s: %w", p.branch, refErr)
		}
		err = w.Checkout(&git.CheckoutOptions{
			Hash: ref.Hash(),
		})
	}
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("checkout: %w", err)
	}

	return tmpDir, cleanup, nil
}

func (p *RemoteGitProvider) HeadCommit() (string, error) {
	cache, err := p.ensureCache()
	if err != nil {
		return "", err
	}
	ref, err := cache.Reference(plumbing.NewRemoteReferenceName("origin", p.branch), true)
	if err != nil {
		return "", fmt.Errorf("resolve branch %s: %w", p.branch, err)
	}
	return ref.Hash().String(), nil
}

func (p *RemoteGitProvider) GetFile(commitHash, relPath string) ([]byte, error) {
	cache, err := p.ensureCache()
	if err != nil {
		return nil, err
	}
	commit, err := cache.CommitObject(plumbing.NewHash(commitHash))
	if err != nil {
		return nil, fmt.Errorf("commit %s: %w", commitHash, err)
	}
	tree, err := commit.Tree()
	if err != nil {
		return nil, err
	}
	file, err := tree.File(relPath)
	if err != nil {
		return nil, fmt.Errorf("file %s: %w", relPath, err)
	}
	content, err := file.Contents()
	if err != nil {
		return nil, err
	}
	return []byte(content), nil
}

func (p *RemoteGitProvider) Log(relPath string, limit int) ([]CommitInfo, error) {
	cache, err := p.ensureCache()
	if err != nil {
		return nil, err
	}

	opts := &git.LogOptions{Order: git.LogOrderCommitterTime}
	if relPath != "" {
		opts.PathFilter = func(path string) bool { return path == relPath }
	}

	iter, err := cache.Log(opts)
	if err != nil {
		return nil, err
	}

	var commits []CommitInfo
	_ = iter.ForEach(func(c *object.Commit) error {
		if limit > 0 && len(commits) >= limit {
			return fmt.Errorf("limit reached")
		}
		commits = append(commits, CommitInfo{
			Hash:      c.Hash.String(),
			Author:    c.Author.Name,
			Message:   c.Message,
			Timestamp: c.Author.When,
		})
		return nil
	})
	return commits, nil
}

func (p *RemoteGitProvider) Diff(fromCommit, toCommit string) ([]DiffEntry, error) {
	cache, err := p.ensureCache()
	if err != nil {
		return nil, err
	}

	from, err := cache.CommitObject(plumbing.NewHash(fromCommit))
	if err != nil {
		return nil, err
	}
	to, err := cache.CommitObject(plumbing.NewHash(toCommit))
	if err != nil {
		return nil, err
	}

	fromTree, _ := from.Tree()
	toTree, _ := to.Tree()
	changes, err := fromTree.Diff(toTree)
	if err != nil {
		return nil, err
	}

	var entries []DiffEntry
	for _, change := range changes {
		entry := DiffEntry{Path: changePath(change)}
		switch {
		case change.From.Name == "":
			entry.Type = "add"
		case change.To.Name == "":
			entry.Type = "delete"
		default:
			entry.Type = "modify"
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

package gitrepo

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// LocalGitProvider manages a local git repo for a tenant.
type LocalGitProvider struct {
	repoPath string
	tenantID uint64
	mu       sync.Mutex
	repo     *git.Repository
}

// NewLocalProvider opens or initializes a local git repo for a tenant.
func NewLocalProvider(basePath string, tenantID uint64) (*LocalGitProvider, error) {
	repoPath := filepath.Join(basePath, fmt.Sprintf("tenant-%d", tenantID))

	repo, err := git.PlainOpen(repoPath)
	if err != nil {
		// Init new repo
		if err := os.MkdirAll(repoPath, 0o755); err != nil {
			return nil, fmt.Errorf("mkdir %s: %w", repoPath, err)
		}
		repo, err = git.PlainInit(repoPath, false)
		if err != nil {
			return nil, fmt.Errorf("git init %s: %w", repoPath, err)
		}
	}
	return &LocalGitProvider{repoPath: repoPath, tenantID: tenantID, repo: repo}, nil
}

func (p *LocalGitProvider) WriteFile(relPath string, content []byte, author, message string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	fullPath := filepath.Join(p.repoPath, relPath)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return "", fmt.Errorf("mkdir: %w", err)
	}
	if err := os.WriteFile(fullPath, content, 0o644); err != nil {
		return "", fmt.Errorf("write file: %w", err)
	}

	w, err := p.repo.Worktree()
	if err != nil {
		return "", fmt.Errorf("worktree: %w", err)
	}
	if _, err := w.Add(relPath); err != nil {
		return "", fmt.Errorf("git add: %w", err)
	}

	hash, err := w.Commit(message, &git.CommitOptions{
		Author: &object.Signature{
			Name:  author,
			Email: author + "@cms.local",
			When:  time.Now(),
		},
	})
	if err != nil {
		return "", fmt.Errorf("git commit: %w", err)
	}
	return hash.String(), nil
}

func (p *LocalGitProvider) DeleteFile(relPath string, author, message string) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	fullPath := filepath.Join(p.repoPath, relPath)
	if err := os.Remove(fullPath); err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("remove file: %w", err)
	}

	w, err := p.repo.Worktree()
	if err != nil {
		return "", fmt.Errorf("worktree: %w", err)
	}
	if _, err := w.Remove(relPath); err != nil {
		return "", fmt.Errorf("git rm: %w", err)
	}

	hash, err := w.Commit(message, &git.CommitOptions{
		Author: &object.Signature{
			Name:  author,
			Email: author + "@cms.local",
			When:  time.Now(),
		},
	})
	if err != nil {
		return "", fmt.Errorf("git commit: %w", err)
	}
	return hash.String(), nil
}

func (p *LocalGitProvider) HeadCommit() (string, error) {
	ref, err := p.repo.Head()
	if err != nil {
		return "", fmt.Errorf("head: %w", err)
	}
	return ref.Hash().String(), nil
}

func (p *LocalGitProvider) GetFile(commitHash, relPath string) ([]byte, error) {
	hash := plumbing.NewHash(commitHash)
	commit, err := p.repo.CommitObject(hash)
	if err != nil {
		return nil, fmt.Errorf("commit %s: %w", commitHash, err)
	}
	tree, err := commit.Tree()
	if err != nil {
		return nil, fmt.Errorf("tree: %w", err)
	}
	file, err := tree.File(relPath)
	if err != nil {
		return nil, fmt.Errorf("file %s: %w", relPath, err)
	}
	content, err := file.Contents()
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", relPath, err)
	}
	return []byte(content), nil
}

func (p *LocalGitProvider) Log(relPath string, limit int) ([]CommitInfo, error) {
	opts := &git.LogOptions{
		Order: git.LogOrderCommitterTime,
	}
	if relPath != "" {
		opts.PathFilter = func(path string) bool {
			return path == relPath
		}
	}

	iter, err := p.repo.Log(opts)
	if err != nil {
		return nil, fmt.Errorf("git log: %w", err)
	}

	var commits []CommitInfo
	err = iter.ForEach(func(c *object.Commit) error {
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
	// "limit reached" is expected
	if err != nil && err.Error() != "limit reached" {
		return nil, err
	}
	return commits, nil
}

func (p *LocalGitProvider) Diff(fromCommit, toCommit string) ([]DiffEntry, error) {
	from, err := p.repo.CommitObject(plumbing.NewHash(fromCommit))
	if err != nil {
		return nil, fmt.Errorf("from commit: %w", err)
	}
	to, err := p.repo.CommitObject(plumbing.NewHash(toCommit))
	if err != nil {
		return nil, fmt.Errorf("to commit: %w", err)
	}

	fromTree, _ := from.Tree()
	toTree, _ := to.Tree()

	changes, err := fromTree.Diff(toTree)
	if err != nil {
		return nil, fmt.Errorf("diff: %w", err)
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

// Checkout exports the repository tree at the given commit to a fresh temp
// directory and returns its path.  Pass an empty commitHash to use HEAD.
//
// Implementation note: we deliberately avoid git.PlainClone here because it
// internally invokes the system git binary via the local transport protocol
// (git-upload-pack), which in Git ≥ 2.35.2 enforces the "safe.directory"
// ownership check.  When the on-disk repo was created by a different OS user
// (e.g. root during initial deployment) the system git binary refuses to
// serve it, producing "fatal: detected dubious ownership …".
//
// By working directly through the already-opened p.repo handle and using
// go-git's tree/blob APIs we extract files without ever spawning an external
// git process, so the ownership check is never triggered.
func (p *LocalGitProvider) Checkout(commitHash string) (string, func(), error) {
	tmpDir, err := os.MkdirTemp("", fmt.Sprintf("build-tenant-%d-*", p.tenantID))
	if err != nil {
		return "", nil, fmt.Errorf("mkdtemp: %w", err)
	}
	cleanup := func() { os.RemoveAll(tmpDir) }

	// Resolve target commit hash.
	var targetHash plumbing.Hash
	if commitHash != "" {
		targetHash = plumbing.NewHash(commitHash)
	} else {
		ref, err := p.repo.Head()
		if err != nil {
			// Empty repo (no commits yet) — return the sentinel error so the
			// caller can fall back to an ephemeral build directory.
			cleanup()
			return "", nil, fmt.Errorf("head: %w", err)
		}
		targetHash = ref.Hash()
	}

	commit, err := p.repo.CommitObject(targetHash)
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("commit %s: %w", targetHash, err)
	}

	tree, err := commit.Tree()
	if err != nil {
		cleanup()
		return "", nil, fmt.Errorf("tree: %w", err)
	}

	// Walk every file in the tree and write it to tmpDir.
	if err := tree.Files().ForEach(func(f *object.File) error {
		content, err := f.Contents()
		if err != nil {
			return fmt.Errorf("read %s: %w", f.Name, err)
		}
		outPath := filepath.Join(tmpDir, f.Name)
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", filepath.Dir(outPath), err)
		}
		// filemode.FileMode.ToOSFileMode() returns (os.FileMode, error).
		perm := os.FileMode(0o644)
		if osMode, err := f.Mode.ToOSFileMode(); err == nil {
			perm = osMode.Perm()
		}
		return os.WriteFile(outPath, []byte(content), perm)
	}); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("extract tree: %w", err)
	}

	return tmpDir, cleanup, nil
}

// RepoPath returns the filesystem path to the repo.
func (p *LocalGitProvider) RepoPath() string {
	return p.repoPath
}

func changePath(c *object.Change) string {
	if c.To.Name != "" {
		return c.To.Name
	}
	return c.From.Name
}

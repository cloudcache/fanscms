package gitrepo

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestProvider(t *testing.T) *LocalGitProvider {
	t.Helper()
	tmpDir := t.TempDir()
	p, err := NewLocalProvider(tmpDir, 1)
	require.NoError(t, err)
	return p
}

func TestNewLocalProvider_InitNew(t *testing.T) {
	tmpDir := t.TempDir()
	p, err := NewLocalProvider(tmpDir, 1)
	require.NoError(t, err)

	gitDir := filepath.Join(p.RepoPath(), ".git")
	_, err = os.Stat(gitDir)
	assert.NoError(t, err, ".git directory should exist")
}

func TestNewLocalProvider_OpenExisting(t *testing.T) {
	tmpDir := t.TempDir()
	p1, err := NewLocalProvider(tmpDir, 1)
	require.NoError(t, err)

	// Write something so repo has a commit
	_, err = p1.WriteFile("test.txt", []byte("hello"), "test", "init")
	require.NoError(t, err)

	// Open again — should not error
	p2, err := NewLocalProvider(tmpDir, 1)
	require.NoError(t, err)
	assert.Equal(t, p1.RepoPath(), p2.RepoPath())
}

func TestWriteFile_Template(t *testing.T) {
	p := newTestProvider(t)
	hash, err := p.WriteFile("templates/blog/layouts/single.html", []byte("<h1>{{.Title}}</h1>"), "alice", "add template")
	require.NoError(t, err)
	assert.Len(t, hash, 40)

	// Verify file exists
	content, err := os.ReadFile(filepath.Join(p.RepoPath(), "templates/blog/layouts/single.html"))
	require.NoError(t, err)
	assert.Equal(t, "<h1>{{.Title}}</h1>", string(content))
}

func TestWriteFile_Content(t *testing.T) {
	p := newTestProvider(t)
	hash, err := p.WriteFile("content/markdown/uuid-1/body.md", []byte("# Hello"), "alice", "add content")
	require.NoError(t, err)
	assert.Len(t, hash, 40)
}

func TestMultipleWritesSameFile(t *testing.T) {
	p := newTestProvider(t)

	h1, err := p.WriteFile("file.txt", []byte("v1"), "alice", "v1")
	require.NoError(t, err)

	h2, err := p.WriteFile("file.txt", []byte("v2"), "alice", "v2")
	require.NoError(t, err)

	h3, err := p.WriteFile("file.txt", []byte("v3"), "alice", "v3")
	require.NoError(t, err)

	// All hashes should be different
	assert.NotEqual(t, h1, h2)
	assert.NotEqual(t, h2, h3)

	// Log should have 3 entries
	logs, err := p.Log("file.txt", 10)
	require.NoError(t, err)
	assert.Len(t, logs, 3)
}

func TestGetFileAtCommit(t *testing.T) {
	p := newTestProvider(t)

	h1, err := p.WriteFile("file.txt", []byte("version-1"), "alice", "v1")
	require.NoError(t, err)

	_, err = p.WriteFile("file.txt", []byte("version-2"), "alice", "v2")
	require.NoError(t, err)

	// Get file at v1
	content, err := p.GetFile(h1, "file.txt")
	require.NoError(t, err)
	assert.Equal(t, "version-1", string(content))
}

func TestHeadCommit(t *testing.T) {
	p := newTestProvider(t)

	hash, err := p.WriteFile("file.txt", []byte("data"), "alice", "init")
	require.NoError(t, err)

	head, err := p.HeadCommit()
	require.NoError(t, err)
	assert.Equal(t, hash, head)
}

func TestLog(t *testing.T) {
	p := newTestProvider(t)

	for i := 0; i < 3; i++ {
		_, err := p.WriteFile("file.txt", []byte(fmt.Sprintf("v%d", i)), "alice", fmt.Sprintf("commit %d", i))
		require.NoError(t, err)
	}

	logs, err := p.Log("file.txt", 10)
	require.NoError(t, err)
	assert.Len(t, logs, 3)
	// Most recent first
	assert.Equal(t, "commit 2", logs[0].Message)
	assert.Equal(t, "commit 0", logs[2].Message)
}

func TestLogWithLimit(t *testing.T) {
	p := newTestProvider(t)
	for i := 0; i < 5; i++ {
		_, err := p.WriteFile("file.txt", []byte(fmt.Sprintf("v%d", i)), "alice", fmt.Sprintf("c%d", i))
		require.NoError(t, err)
	}

	logs, err := p.Log("file.txt", 2)
	require.NoError(t, err)
	assert.Len(t, logs, 2)
}

func TestCheckout(t *testing.T) {
	p := newTestProvider(t)

	h1, err := p.WriteFile("file.txt", []byte("v1-content"), "alice", "v1")
	require.NoError(t, err)

	_, err = p.WriteFile("file.txt", []byte("v2-content"), "alice", "v2")
	require.NoError(t, err)

	// Checkout v1
	workDir, cleanup, err := p.Checkout(h1)
	require.NoError(t, err)
	defer cleanup()

	content, err := os.ReadFile(filepath.Join(workDir, "file.txt"))
	require.NoError(t, err)
	assert.Equal(t, "v1-content", string(content))
}

func TestCheckoutHEAD(t *testing.T) {
	p := newTestProvider(t)

	_, err := p.WriteFile("file.txt", []byte("latest"), "alice", "latest")
	require.NoError(t, err)

	workDir, cleanup, err := p.Checkout("")
	require.NoError(t, err)
	defer cleanup()

	content, err := os.ReadFile(filepath.Join(workDir, "file.txt"))
	require.NoError(t, err)
	assert.Equal(t, "latest", string(content))
}

func TestCheckoutCleanup(t *testing.T) {
	p := newTestProvider(t)
	_, err := p.WriteFile("file.txt", []byte("data"), "alice", "init")
	require.NoError(t, err)

	workDir, cleanup, err := p.Checkout("")
	require.NoError(t, err)

	// Dir exists
	_, err = os.Stat(workDir)
	assert.NoError(t, err)

	cleanup()

	// Dir should be gone
	_, err = os.Stat(workDir)
	assert.True(t, os.IsNotExist(err))
}

func TestDeleteFile(t *testing.T) {
	p := newTestProvider(t)

	_, err := p.WriteFile("file.txt", []byte("data"), "alice", "add")
	require.NoError(t, err)

	hash, err := p.DeleteFile("file.txt", "alice", "delete file")
	require.NoError(t, err)
	assert.Len(t, hash, 40)

	// File should not exist on disk
	_, err = os.Stat(filepath.Join(p.RepoPath(), "file.txt"))
	assert.True(t, os.IsNotExist(err))
}

func TestWriteEmptyContent(t *testing.T) {
	p := newTestProvider(t)
	hash, err := p.WriteFile("empty.txt", []byte{}, "alice", "empty file")
	require.NoError(t, err)
	assert.Len(t, hash, 40)
}

func TestConcurrentWrites(t *testing.T) {
	p := newTestProvider(t)

	var wg sync.WaitGroup
	errors := make([]error, 10)

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, errors[idx] = p.WriteFile(
				fmt.Sprintf("file-%d.txt", idx),
				[]byte(fmt.Sprintf("content-%d", idx)),
				"alice",
				fmt.Sprintf("write %d", idx),
			)
		}(i)
	}
	wg.Wait()

	for i, err := range errors {
		assert.NoError(t, err, "goroutine %d should not error", i)
	}

	// All files should exist
	for i := 0; i < 10; i++ {
		_, err := os.Stat(filepath.Join(p.RepoPath(), fmt.Sprintf("file-%d.txt", i)))
		assert.NoError(t, err)
	}
}

func TestDiff(t *testing.T) {
	p := newTestProvider(t)

	h1, err := p.WriteFile("file.txt", []byte("v1"), "alice", "v1")
	require.NoError(t, err)

	h2, err := p.WriteFile("file.txt", []byte("v2"), "alice", "v2")
	require.NoError(t, err)

	entries, err := p.Diff(h1, h2)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
	assert.Equal(t, "file.txt", entries[0].Path)
	assert.Equal(t, "modify", entries[0].Type)
}

package search

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type allowAllChecker struct{}

func (allowAllChecker) Check(_ string) bool { return true }

type denyPrefixChecker struct {
	prefix string
}

func (c denyPrefixChecker) Check(p string) bool {
	return p != c.prefix && !strings.HasPrefix(p, c.prefix+"/")
}

func TestIndexBuildSearchAndDirSizes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "docs", "nested"), 0750))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "secret"), 0750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "docs", "readme.md"), []byte("hello"), 0640))
	require.NoError(t, os.WriteFile(filepath.Join(root, "docs", "nested", "notes.txt"), []byte("0123456789"), 0640))
	require.NoError(t, os.WriteFile(filepath.Join(root, "secret", "readme-secret.md"), []byte("classified"), 0640))

	idx, err := NewIndex(root)
	require.NoError(t, err)
	require.NoError(t, idx.BuildSync())
	require.True(t, idx.Ready())

	// Cached folder sizes
	size, ok := idx.DirSize(".", "/docs")
	require.True(t, ok)
	require.Equal(t, int64(15), size)

	size, ok = idx.DirSize(".", "/docs/nested")
	require.True(t, ok)
	require.Equal(t, int64(10), size)

	size, ok = idx.DirSize(".", "/")
	require.True(t, ok)
	require.Equal(t, int64(25), size)

	// Search with rule checker excluding /secret
	var got []Entry
	var rels []string
	err = idx.Search(context.Background(), ".", "/", "readme", denyPrefixChecker{prefix: "/secret"}, func(relPath string, entry Entry) error {
		rels = append(rels, relPath)
		got = append(got, entry)
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, []string{"docs/readme.md"}, rels)
	require.Len(t, got, 1)
	require.Equal(t, int64(5), got[0].Size)

	// Search scoped to a user directory
	rels = nil
	err = idx.Search(context.Background(), "/docs", "/", "notes", allowAllChecker{}, func(relPath string, _ Entry) error {
		rels = append(rels, relPath)
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, []string{"nested/notes.txt"}, rels)
}

func TestIndexLiveFsnotifyUpdates(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "live"), 0750))

	idx, err := NewIndex(root)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	require.NoError(t, idx.Start(ctx))
	defer func() { _ = idx.Close() }()

	require.Eventually(t, idx.Ready, 3*time.Second, 20*time.Millisecond)

	// Create a file and verify index + folder size update automatically
	fPath := filepath.Join(root, "live", "report.pdf")
	require.NoError(t, os.WriteFile(fPath, []byte("12345678"), 0640))

	require.Eventually(t, func() bool {
		sz, ok := idx.DirSize(".", "/live")
		return ok && sz == 8
	}, 3*time.Second, 30*time.Millisecond)

	var found []string
	err = idx.Search(context.Background(), ".", "/", "type:pdf report", allowAllChecker{}, func(relPath string, _ Entry) error {
		found = append(found, relPath)
		return nil
	})
	require.NoError(t, err)
	require.Equal(t, []string{"live/report.pdf"}, found)

	// Remove the file and verify folder size returns to 0
	require.NoError(t, os.Remove(fPath))
	require.Eventually(t, func() bool {
		sz, ok := idx.DirSize(".", "/live")
		return ok && sz == 0
	}, 3*time.Second, 30*time.Millisecond)
}

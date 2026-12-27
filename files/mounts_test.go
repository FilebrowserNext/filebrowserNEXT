package files

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/spf13/afero"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
)

func newTestMountFs(t *testing.T) (m *MountFs, root, media, docs string) {
	t.Helper()
	root, media, docs = t.TempDir(), t.TempDir(), t.TempDir()
	for _, file := range []string{
		filepath.Join(root, "own.txt"),
		filepath.Join(media, "song.txt"),
		filepath.Join(docs, "note.txt"),
	} {
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A folder of the user's with the name of a source is hidden by it.
	if err := os.Mkdir(filepath.Join(root, "media"), 0o750); err != nil {
		t.Fatal(err)
	}
	m = NewMountFs(NewFs(afero.NewOsFs(), root, false), []Mount{
		{Name: "media", Path: media},
		{Name: "docs", Path: docs, ReadOnly: true},
	}, false)
	return m, root, media, docs
}

func names(t *testing.T, fsys afero.Fs, dir string) []string {
	t.Helper()
	infos, err := afero.ReadDir(fsys, dir)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, info := range infos {
		out = append(out, info.Name())
	}
	return out
}

func TestMountFsListsAndReads(t *testing.T) {
	m, _, media, _ := newTestMountFs(t)

	if got := names(t, m, "/"); !slices.Equal(got, []string{"docs", "media", "own.txt"}) {
		t.Fatalf("root lists %v", got)
	}
	if got := names(t, m, "/media"); !slices.Equal(got, []string{"song.txt"}) {
		t.Fatalf("source lists %v", got)
	}
	if info, err := m.Stat("/media"); err != nil || info.Name() != "media" {
		t.Fatalf("source is named %v, %v", info, err)
	}
	if full, err := m.RealPath("/media/song.txt"); err != nil || full != filepath.Join(media, "song.txt") {
		t.Fatalf("real path %q, %v", full, err)
	}
}

func TestMountFsProtects(t *testing.T) {
	m, _, media, docs := newTestMountFs(t)

	for name, op := range map[string]func() error{
		"remove root":          func() error { return m.RemoveAll("/") },
		"remove mount point":   func() error { return m.RemoveAll("/media") },
		"rename mount point":   func() error { return m.Rename("/media", "/other") },
		"rename onto a source": func() error { return m.Rename("/own.txt", "/media") },
		"write read-only": func() error {
			_, err := m.OpenFile("/docs/new", os.O_CREATE|os.O_WRONLY, 0o600)
			return err
		},
		"create read-only":   func() error { _, err := m.Create("/docs/new"); return err },
		"delete read-only":   func() error { return m.Remove("/docs/note.txt") },
		"move out read-only": func() error { return m.Rename("/docs/note.txt", "/note.txt") },
		"mkdir read-only":    func() error { return m.MkdirAll("/docs/new", 0o750) },
		"dot segments":       func() error { return m.RemoveAll("/media/sub/..") },
	} {
		if err := op(); !errors.Is(err, os.ErrPermission) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	for _, file := range []string{filepath.Join(media, "song.txt"), filepath.Join(docs, "note.txt")} {
		if _, err := os.Stat(file); err != nil {
			t.Errorf("%s was lost: %v", file, err)
		}
	}
	if err := m.Rename("/own.txt", "/media/own.txt"); !errors.Is(err, fberrors.ErrCrossSource) {
		t.Errorf("cross source rename: got %v", err)
	}
}

func TestMountFsConfinesSymlinks(t *testing.T) {
	m, root, media, _ := newTestMountFs(t)
	if err := os.Symlink(filepath.Join(root, "own.txt"), filepath.Join(media, "escape")); err != nil {
		t.Skip(err)
	}
	if _, err := m.Open("/media/escape"); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("a link out of the source opened: %v", err)
	}
}

func TestSubNeverExposesSourcesFromRoot(t *testing.T) {
	m, _, _, _ := newTestMountFs(t)

	if got := names(t, Sub(m, "/", false), "/"); slices.Contains(got, "docs") {
		t.Fatalf("share of the root lists %v", got)
	}
	if got := names(t, Sub(m, "/media", false), "/"); !slices.Equal(got, []string{"song.txt"}) {
		t.Fatalf("share of a source lists %v", got)
	}
}

func TestSourceOfAndOverlap(t *testing.T) {
	m, root, media, _ := newTestMountFs(t)

	if SourceOf(m, "/media/x") != "media" || SourceOf(m, "/own.txt") != "" || SourceOf(afero.NewMemMapFs(), "/media") != "" {
		t.Fatal("wrong source")
	}
	if !Overlap(root, filepath.Join(root, "media")) || !Overlap("/", media) || Overlap(root, media) {
		t.Fatal("wrong overlap")
	}
}

func TestFoldCaseFollowsTheSource(t *testing.T) {
	m := NewMountFs(afero.NewMemMapFs(), []Mount{
		{Name: "win", Path: t.TempDir(), CaseInsensitive: true},
		{Name: "unix", Path: t.TempDir()},
	}, false)

	if !FoldCase(m, "/win/a", false) || FoldCase(m, "/unix/a", true) || FoldCase(m, "/own", false) {
		t.Fatal("case folding leaked from one directory to another")
	}
}

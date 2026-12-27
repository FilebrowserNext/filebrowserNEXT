package fileutils

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/afero"

	"github.com/filebrowser/filebrowser/v2/files"
)

func TestMoveFileNeverDestroysItsSource(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "a"), 0o750); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "a", "f")
	if err := os.WriteFile(file, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The same directory seen twice, as two names of one file.
	fs := files.NewMountFs(files.NewFs(afero.NewOsFs(), root, false),
		[]files.Mount{{Name: "again", Path: filepath.Join(root, "a")}}, false)

	if MoveFile(fs, "/a", "/a/b", 0o600, 0o750) == nil {
		t.Error("moved a directory into itself")
	}
	if MoveFile(fs, "/a/f", "/again/f", 0o600, 0o750) == nil {
		t.Error("moved a file onto itself")
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "keep" {
		t.Errorf("source is %q, %v", got, err)
	}
}

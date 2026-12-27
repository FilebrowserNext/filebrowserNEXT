package files

import (
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/spf13/afero"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
)

// Mount is an extra directory shown as a top-level folder of a user filesystem.
type Mount struct {
	Name            string
	Path            string
	ReadOnly        bool
	CaseInsensitive bool
}

type mounted struct {
	Mount
	fs afero.Fs
}

// MountFs is a user filesystem made of a base scope and mounted sources. A
// mount shadows a base entry of the same name. The mount points themselves can
// never be removed, renamed or changed.
type MountFs struct {
	base   afero.Fs
	mounts map[string]mounted
}

var (
	_ afero.Fs      = (*MountFs)(nil)
	_ afero.Lstater = (*MountFs)(nil)
)

const writeFlags = os.O_WRONLY | os.O_RDWR | os.O_CREATE | os.O_TRUNC | os.O_APPEND

// NewMountFs adds mounts on top of base. Each mount is confined like a scope.
func NewMountFs(base afero.Fs, mounts []Mount, followExternal bool) *MountFs {
	m := &MountFs{base: base, mounts: map[string]mounted{}}
	for _, mount := range mounts {
		m.mounts[mount.Name] = mounted{Mount: mount, fs: NewFs(afero.NewOsFs(), mount.Path, followExternal)}
	}
	return m
}

// route returns the filesystem holding name, the path inside it, and the mount
// it belongs to (nil for the base).
func (m *MountFs) route(name string) (afero.Fs, string, *mounted) {
	clean := path.Clean("/" + filepath.ToSlash(name))
	first, rest, _ := strings.Cut(clean[1:], "/")
	if mount, ok := m.mounts[first]; ok {
		return mount.fs, "/" + rest, &mount
	}
	return m.base, name, nil
}

// writable routes a modification, refusing read-only sources, mount points and
// the root itself.
func (m *MountFs) writable(name string) (afero.Fs, string, error) {
	target, rel, mount := m.route(name)
	root := path.Clean("/"+filepath.ToSlash(name)) == "/"
	if root || (mount != nil && (mount.ReadOnly || rel == "/")) {
		return nil, "", &os.PathError{Op: "write", Path: name, Err: fberrors.ErrProtectedPath}
	}
	return target, rel, nil
}

func (m *MountFs) Name() string { return "MountFs" }

func (m *MountFs) Create(name string) (afero.File, error) {
	target, rel, err := m.writable(name)
	if err != nil {
		return nil, err
	}
	return target.Create(rel)
}

func (m *MountFs) Mkdir(name string, perm os.FileMode) error {
	target, rel, mount := m.route(name)
	if mount != nil && rel == "/" {
		return &os.PathError{Op: "mkdir", Path: name, Err: fs.ErrExist}
	}
	if mount != nil && mount.ReadOnly {
		return &os.PathError{Op: "mkdir", Path: name, Err: fberrors.ErrProtectedPath}
	}
	return target.Mkdir(rel, perm)
}

func (m *MountFs) MkdirAll(name string, perm os.FileMode) error {
	target, rel, mount := m.route(name)
	// A directory that is already there needs no write access.
	if info, err := target.Stat(rel); err == nil && info.IsDir() {
		return nil
	}
	if mount != nil && mount.ReadOnly {
		return &os.PathError{Op: "mkdir", Path: name, Err: fberrors.ErrProtectedPath}
	}
	return target.MkdirAll(rel, perm)
}

func (m *MountFs) Open(name string) (afero.File, error) {
	target, rel, _ := m.route(name)
	file, err := target.Open(rel)
	if err != nil {
		return nil, err
	}
	switch path.Clean("/" + filepath.ToSlash(name)) {
	case "/":
		return &rootDir{File: file, fs: m}, nil
	default:
		return m.named(file, name), nil
	}
}

func (m *MountFs) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	if flag&writeFlags == 0 {
		return m.Open(name)
	}
	target, rel, err := m.writable(name)
	if err != nil {
		return nil, err
	}
	return target.OpenFile(rel, flag, perm)
}

func (m *MountFs) Remove(name string) error {
	target, rel, err := m.writable(name)
	if err != nil {
		return err
	}
	return target.Remove(rel)
}

func (m *MountFs) RemoveAll(name string) error {
	target, rel, err := m.writable(name)
	if err != nil {
		return err
	}
	return target.RemoveAll(rel)
}

// Rename moves within one source. Across sources it fails like a move across
// devices, so callers fall back to copy then delete.
func (m *MountFs) Rename(oldname, newname string) error {
	oldFs, oldRel, err := m.writable(oldname)
	if err != nil {
		return err
	}
	_, newRel, err := m.writable(newname)
	if err != nil {
		return err
	}
	_, _, oldMount := m.route(oldname)
	_, _, newMount := m.route(newname)
	if mountName(oldMount) != mountName(newMount) {
		return &os.LinkError{Op: "rename", Old: oldname, New: newname, Err: fberrors.ErrCrossSource}
	}
	return oldFs.Rename(oldRel, newRel)
}

func mountName(m *mounted) string {
	if m == nil {
		return ""
	}
	return m.Name
}

func (m *MountFs) Stat(name string) (os.FileInfo, error) {
	target, rel, mount := m.route(name)
	info, err := target.Stat(rel)
	if err != nil || mount == nil || rel != "/" {
		return info, err
	}
	return mountInfo{FileInfo: info, name: mount.Name}, nil
}

func (m *MountFs) LstatIfPossible(name string) (os.FileInfo, bool, error) {
	target, rel, mount := m.route(name)
	// A mount point is a directory, even when its path is a symlink.
	if mount != nil && rel == "/" {
		info, err := m.Stat(name)
		return info, false, err
	}
	if lstater, ok := target.(afero.Lstater); ok {
		return lstater.LstatIfPossible(rel)
	}
	info, err := target.Stat(rel)
	return info, false, err
}

func (m *MountFs) Chmod(name string, mode os.FileMode) error {
	target, rel, err := m.writable(name)
	if err != nil {
		return err
	}
	return target.Chmod(rel, mode)
}

func (m *MountFs) Chown(name string, uid, gid int) error {
	target, rel, err := m.writable(name)
	if err != nil {
		return err
	}
	return target.Chown(rel, uid, gid)
}

func (m *MountFs) Chtimes(name string, atime, mtime time.Time) error {
	target, rel, err := m.writable(name)
	if err != nil {
		return err
	}
	return target.Chtimes(rel, atime, mtime)
}

// RealPath returns the on-disk path of name.
func (m *MountFs) RealPath(name string) (string, error) {
	target, rel, _ := m.route(name)
	if base := BasePath(target); base != nil {
		return base.RealPath(rel)
	}
	return "", os.ErrNotExist
}

// named keeps the source name on the mount point, not its directory name.
func (m *MountFs) named(file afero.File, name string) afero.File {
	if _, rel, mount := m.route(name); mount != nil && rel == "/" {
		return &mountDir{File: file, name: mount.Name}
	}
	return file
}

type mountInfo struct {
	os.FileInfo
	name string
}

func (i mountInfo) Name() string { return i.name }

type mountDir struct {
	afero.File
	name string
}

func (d *mountDir) Stat() (os.FileInfo, error) {
	info, err := d.File.Stat()
	if err != nil {
		return nil, err
	}
	return mountInfo{FileInfo: info, name: d.name}, nil
}

// rootDir lists the base scope plus the mount points.
type rootDir struct {
	afero.File
	fs      *MountFs
	entries []os.FileInfo
	loaded  bool
}

func (d *rootDir) load() error {
	if d.loaded {
		return nil
	}
	base, err := d.File.Readdir(-1)
	if err != nil {
		return err
	}
	for _, info := range base {
		if _, shadowed := d.fs.mounts[info.Name()]; !shadowed {
			d.entries = append(d.entries, info)
		}
	}
	for name := range d.fs.mounts {
		// A source whose directory is unavailable is left out of the listing.
		if info, err := d.fs.Stat("/" + name); err == nil && info.IsDir() {
			d.entries = append(d.entries, info)
		}
	}
	sort.Slice(d.entries, func(i, j int) bool { return d.entries[i].Name() < d.entries[j].Name() })
	d.loaded = true
	return nil
}

func (d *rootDir) Readdir(count int) ([]os.FileInfo, error) {
	if err := d.load(); err != nil {
		return nil, err
	}
	if count <= 0 {
		entries := d.entries
		d.entries = nil
		return entries, nil
	}
	if len(d.entries) == 0 {
		return nil, io.EOF
	}
	n := min(count, len(d.entries))
	entries := d.entries[:n]
	d.entries = d.entries[n:]
	return entries, nil
}

func (d *rootDir) Readdirnames(count int) ([]string, error) {
	entries, err := d.Readdir(count)
	names := make([]string, len(entries))
	for i, info := range entries {
		names[i] = info.Name()
	}
	return names, err
}

// Mounted reports whether fsys has sources mounted on it.
func Mounted(fsys afero.Fs) bool {
	_, ok := fsys.(*MountFs)
	return ok
}

// FoldCase reports whether rules for name are matched without case: it follows
// the source holding name, and base for the user's own scope. A source that
// ignores case must not loosen the rules of another directory.
func FoldCase(fsys afero.Fs, name string, base bool) bool {
	if m, ok := fsys.(*MountFs); ok {
		if _, _, mount := m.route(name); mount != nil {
			return mount.CaseInsensitive
		}
	}
	return base
}

// Sub returns the filesystem rooted at dir, as used by public shares. Rooting
// at "/" exposes the base scope only, never the mounted sources.
func Sub(fsys afero.Fs, dir string, followExternal bool) afero.Fs {
	if m, ok := fsys.(*MountFs); ok {
		target, rel, _ := m.route(dir)
		return NewFs(target, rel, followExternal)
	}
	return NewFs(fsys, dir, followExternal)
}

// Protected reports whether name is a mount point or inside a read-only source,
// for handlers that must refuse before doing anything else.
func Protected(fsys afero.Fs, name string) bool {
	if m, ok := fsys.(*MountFs); ok {
		_, _, err := m.writable(name)
		return err != nil
	}
	return false
}

// SourceOf names the source holding name, or "" for the user's own scope.
func SourceOf(fsys afero.Fs, name string) string {
	if m, ok := fsys.(*MountFs); ok {
		_, _, mount := m.route(name)
		return mountName(mount)
	}
	return ""
}

// Overlap reports whether one directory is, or is inside, the other, once
// symbolic links are resolved. The same file must never be reachable under two
// names: a move between them would destroy it.
func Overlap(a, b string) bool {
	resolve := func(p string) string {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			p = resolved
		}
		return strings.TrimSuffix(filepath.Clean(p), string(filepath.Separator)) + string(filepath.Separator)
	}
	ra, rb := resolve(a), resolve(b)
	return strings.HasPrefix(ra, rb) || strings.HasPrefix(rb, ra)
}

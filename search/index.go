package search

import (
	"context"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/filebrowser/filebrowser/v2/rules"
)

// Entry represents a single indexed file or directory relative to the index root.
type Entry struct {
	Path      string
	Name      string
	LowerName string
	IsDir     bool
	Size      int64
	ModTime   time.Time
}

// Index maintains an in-memory file index and recursive directory size cache
// updated incrementally via fsnotify.
type Index struct {
	root string

	mu         sync.RWMutex
	entries    map[string]*Entry
	dirSizes   map[string]int64
	watchLimit atomic.Bool

	ready atomic.Bool

	watcherMu sync.Mutex
	watcher   *fsnotify.Watcher
	stopOnce  sync.Once
	stopCh    chan struct{}
	doneCh    chan struct{}
}

// NewIndex creates a new in-memory search & folder-size index rooted at root.
func NewIndex(root string) (*Index, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	return &Index{
		root:     filepath.Clean(absRoot),
		entries:  make(map[string]*Entry),
		dirSizes: make(map[string]int64),
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}, nil
}

// Root returns the absolute filesystem path indexed by this Index.
func (idx *Index) Root() string {
	return idx.root
}

// Ready reports whether the initial filesystem scan has completed.
func (idx *Index) Ready() bool {
	return idx.ready.Load()
}

// Stats returns the number of indexed entries, tracked directories, and readiness.
func (idx *Index) Stats() (entries, dirs int, ready bool) {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return len(idx.entries), len(idx.dirSizes), idx.ready.Load()
}

// Start performs the initial scan and starts watching filesystem events in the background.
func (idx *Index) Start(ctx context.Context) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	idx.watcherMu.Lock()
	idx.watcher = w
	idx.watcherMu.Unlock()

	go func() {
		defer close(idx.doneCh)
		defer func() {
			idx.watcherMu.Lock()
			if idx.watcher != nil {
				_ = idx.watcher.Close()
				idx.watcher = nil
			}
			idx.watcherMu.Unlock()
		}()

		if err := idx.BuildSync(); err != nil {
			log.Printf("[WARN] search index initial scan failed: %v", err)
		}

		idx.watchLoop(ctx, w)
	}()

	return nil
}

// BuildSync scans the root directory synchronously and populates the index and folder sizes.
func (idx *Index) BuildSync() error {
	newEntries := make(map[string]*Entry)
	newDirSizes := map[string]int64{"/": 0}

	err := filepath.WalkDir(idx.root, func(diskPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}

		vPath, ok := idx.toVirtualPath(diskPath)
		if !ok {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return nil
		}

		isDir := info.IsDir()
		if isDir {
			idx.addWatch(diskPath)
			if _, exists := newDirSizes[vPath]; !exists {
				newDirSizes[vPath] = 0
			}
			if vPath == "/" {
				return nil
			}
		}

		name := info.Name()
		size := info.Size()
		if isDir {
			size = 0
		}

		newEntries[vPath] = &Entry{
			Path:      vPath,
			Name:      name,
			LowerName: strings.ToLower(name),
			IsDir:     isDir,
			Size:      size,
			ModTime:   info.ModTime(),
		}

		if !isDir && size > 0 {
			addSizeToAncestors(newDirSizes, vPath, size)
		}

		return nil
	})
	if err != nil {
		return err
	}

	idx.mu.Lock()
	idx.entries = newEntries
	idx.dirSizes = newDirSizes
	idx.mu.Unlock()
	idx.ready.Store(true)

	return nil
}

// Close stops the background watcher and waits for it to exit.
func (idx *Index) Close() error {
	idx.stopOnce.Do(func() {
		close(idx.stopCh)
	})
	idx.watcherMu.Lock()
	hasWatcher := idx.watcher != nil
	idx.watcherMu.Unlock()
	if hasWatcher {
		<-idx.doneCh
	}
	return nil
}

func (idx *Index) watchLoop(ctx context.Context, w *fsnotify.Watcher) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-idx.stopCh:
			return
		case ev, ok := <-w.Events:
			if !ok {
				return
			}
			idx.handleEvent(ev)
		case err, ok := <-w.Errors:
			if !ok {
				return
			}
			log.Printf("[WARN] search index watcher error: %v", err)
		}
	}
}

func (idx *Index) addWatch(diskPath string) {
	idx.watcherMu.Lock()
	w := idx.watcher
	idx.watcherMu.Unlock()
	if w == nil {
		return
	}
	if err := w.Add(diskPath); err != nil {
		if idx.watchLimit.CompareAndSwap(false, true) {
			log.Printf("[WARN] search index could not watch %s (%v); further watch errors suppressed", diskPath, err)
		}
	}
}

func (idx *Index) handleEvent(ev fsnotify.Event) {
	if ev.Op&(fsnotify.Remove|fsnotify.Rename) != 0 {
		idx.removePath(ev.Name)
	}
	if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Chmod) != 0 {
		idx.upsertPath(ev.Name)
	}
}

func (idx *Index) upsertPath(diskPath string) {
	info, err := os.Lstat(diskPath)
	if err != nil {
		// File may have been deleted before we stat'd it.
		idx.removePath(diskPath)
		return
	}

	vPath, ok := idx.toVirtualPath(diskPath)
	if !ok {
		return
	}

	if info.IsDir() {
		idx.indexSubtree(diskPath)
		return
	}

	idx.mu.Lock()
	defer idx.mu.Unlock()

	if vPath == "/" {
		return
	}

	newSize := info.Size()
	var oldSize int64
	if prev, exists := idx.entries[vPath]; exists && !prev.IsDir {
		oldSize = prev.Size
	}

	name := info.Name()
	idx.entries[vPath] = &Entry{
		Path:      vPath,
		Name:      name,
		LowerName: strings.ToLower(name),
		IsDir:     false,
		Size:      newSize,
		ModTime:   info.ModTime(),
	}

	delta := newSize - oldSize
	if delta != 0 {
		addSizeToAncestors(idx.dirSizes, vPath, delta)
	}
}

func (idx *Index) indexSubtree(diskDir string) {
	_ = filepath.WalkDir(diskDir, func(diskPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		vPath, ok := idx.toVirtualPath(diskPath)
		if !ok {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}

		isDir := info.IsDir()
		if isDir {
			idx.addWatch(diskPath)
		}

		idx.mu.Lock()
		if isDir {
			if _, exists := idx.dirSizes[vPath]; !exists {
				idx.dirSizes[vPath] = 0
			}
			if vPath != "/" {
				idx.entries[vPath] = &Entry{
					Path:      vPath,
					Name:      info.Name(),
					LowerName: strings.ToLower(info.Name()),
					IsDir:     true,
					Size:      0,
					ModTime:   info.ModTime(),
				}
			}
		} else {
			newSize := info.Size()
			var oldSize int64
			if prev, exists := idx.entries[vPath]; exists && !prev.IsDir {
				oldSize = prev.Size
			}
			idx.entries[vPath] = &Entry{
				Path:      vPath,
				Name:      info.Name(),
				LowerName: strings.ToLower(info.Name()),
				IsDir:     false,
				Size:      newSize,
				ModTime:   info.ModTime(),
			}
			if delta := newSize - oldSize; delta != 0 {
				addSizeToAncestors(idx.dirSizes, vPath, delta)
			}
		}
		idx.mu.Unlock()
		return nil
	})
}

func (idx *Index) removePath(diskPath string) {
	vPath, ok := idx.toVirtualPath(diskPath)
	if !ok || vPath == "/" {
		return
	}

	idx.mu.Lock()
	defer idx.mu.Unlock()

	entry, exists := idx.entries[vPath]
	if !exists {
		return
	}

	if !entry.IsDir {
		delete(idx.entries, vPath)
		if entry.Size != 0 {
			addSizeToAncestors(idx.dirSizes, vPath, -entry.Size)
		}
		return
	}

	// Remove directory and all descendants.
	prefix := vPath + "/"
	removedBytes := idx.dirSizes[vPath]
	delete(idx.entries, vPath)
	delete(idx.dirSizes, vPath)

	for p := range idx.entries {
		if strings.HasPrefix(p, prefix) {
			delete(idx.entries, p)
		}
	}
	for d := range idx.dirSizes {
		if strings.HasPrefix(d, prefix) {
			delete(idx.dirSizes, d)
		}
	}

	if removedBytes != 0 {
		addSizeToAncestors(idx.dirSizes, vPath, -removedBytes)
	}
}

func (idx *Index) toVirtualPath(diskPath string) (string, bool) {
	clean := filepath.Clean(diskPath)
	rel, err := filepath.Rel(idx.root, clean)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	if rel == "." {
		return "/", true
	}
	return "/" + filepath.ToSlash(rel), true
}

func addSizeToAncestors(dirSizes map[string]int64, vPath string, delta int64) {
	cur := path.Dir(vPath)
	for {
		dirSizes[cur] += delta
		if dirSizes[cur] < 0 {
			dirSizes[cur] = 0
		}
		if cur == "/" || cur == "." || cur == "" {
			break
		}
		cur = path.Dir(cur)
	}
}

// normalizeScope combines a user scope (relative to index root) and a request path
// into a clean virtual path inside the index.
func normalizeScope(userScope, reqPath string) (userRoot, fullScope string) {
	u := path.Join("/", filepath.ToSlash(strings.TrimSpace(userScope)))
	r := path.Join("/", filepath.ToSlash(strings.TrimSpace(reqPath)))
	return u, path.Join(u, r)
}

// DirSize returns the cached recursive size in bytes for the directory at userScope + reqPath.
func (idx *Index) DirSize(userScope, reqPath string) (int64, bool) {
	if !idx.ready.Load() {
		return 0, false
	}
	_, fullPath := normalizeScope(userScope, reqPath)

	idx.mu.RLock()
	size, ok := idx.dirSizes[fullPath]
	idx.mu.RUnlock()
	return size, ok
}

// Search queries the in-memory index under userScope + reqPath, applying rules and
// search options identical to Search().
func (idx *Index) Search(
	ctx context.Context,
	userScope, reqPath, query string,
	checker rules.Checker,
	found func(relPath string, entry Entry) error,
) error {
	opts := parseSearch(query)
	userRoot, fullScope := normalizeScope(userScope, reqPath)

	scopePrefix := fullScope
	if scopePrefix != "/" {
		scopePrefix += "/"
	}

	idx.mu.RLock()
	matches := make([]Entry, 0, 64)
	for vPath, e := range idx.entries {
		if ctx.Err() != nil {
			idx.mu.RUnlock()
			return context.Cause(ctx)
		}
		if vPath == fullScope || !strings.HasPrefix(vPath, scopePrefix) {
			continue
		}

		// Compute path relative to the user's root for rule checking.
		var userRelPath string
		if userRoot == "/" {
			userRelPath = vPath
		} else {
			userRelPath = strings.TrimPrefix(vPath, userRoot)
			if userRelPath == "" {
				userRelPath = "/"
			}
		}

		if checker != nil && !checker.Check(userRelPath) {
			continue
		}

		if len(opts.Conditions) > 0 {
			matchedCond := false
			for _, cond := range opts.Conditions {
				if cond(userRelPath) {
					matchedCond = true
					break
				}
			}
			if !matchedCond {
				continue
			}
		}

		if len(opts.Terms) > 0 {
			matchedTerm := false
			for _, term := range opts.Terms {
				name := e.LowerName
				if opts.CaseSensitive {
					name = e.Name
				} else {
					term = strings.ToLower(term)
				}
				if strings.Contains(name, term) {
					matchedTerm = true
					break
				}
			}
			if !matchedTerm {
				continue
			}
		}

		cp := *e
		if cp.IsDir {
			cp.Size = idx.dirSizes[vPath]
		}
		matches = append(matches, cp)
	}
	idx.mu.RUnlock()

	sort.Slice(matches, func(i, j int) bool {
		return matches[i].Path < matches[j].Path
	})

	for _, m := range matches {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		rel := strings.TrimPrefix(m.Path, scopePrefix)
		if err := found(rel, m); err != nil {
			return err
		}
	}

	return nil
}

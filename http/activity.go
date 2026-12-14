package fbhttp

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// The activity tracker backs the admin "Activity" panel. It only lives in
// memory: nothing is written to the database and a restart empties it.
const (
	activityWindow     = 5 * time.Minute
	activityMaxEntries = 1000
	// One account, or all share visitors together, cannot fill the table.
	activityMaxPerUser = 50
	activityMaxPath    = 512
)

const (
	actionBrowse   = "browse"
	actionDownload = "download"
	actionUpload   = "upload"
	actionEdit     = "edit"
	actionDelete   = "delete"
	actionMove     = "move"
	actionSearch   = "search"
	actionShare    = "share"
)

var activity = newActivityTracker(time.Now)

// activityKey identifies a row. UserID 0 is an anonymous share visitor.
type activityKey struct {
	userID uint
	ip     string
}

type activityEntry struct {
	username string
	action   string
	path     string
	lastSeen time.Time
	active   int
	received atomic.Int64
	sent     atomic.Int64
}

// ActivityRecord is one row of the admin panel.
type ActivityRecord struct {
	UserID   uint   `json:"userID"`
	Username string `json:"username"`
	IP       string `json:"ip"`
	Action   string `json:"action"`
	Path     string `json:"path"`
	LastSeen int64  `json:"lastSeen"`
	Active   int    `json:"active"`
	Received int64  `json:"received"`
	Sent     int64  `json:"sent"`
}

type activityTracker struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[activityKey]*activityEntry
}

func newActivityTracker(now func() time.Time) *activityTracker {
	return &activityTracker{now: now, entries: map[activityKey]*activityEntry{}}
}

// begin records the start of a request. An empty action keeps the previous
// one, so background calls (token renewal, thumbnails) don't hide it. It
// returns nil when every row that could make room has a request running.
func (t *activityTracker) begin(key activityKey, username, action, path string) *activityEntry {
	t.mu.Lock()
	defer t.mu.Unlock()

	entry, ok := t.entries[key]
	if !ok {
		t.prune()
		if !t.makeRoom(key.userID) {
			return nil
		}
		entry = &activityEntry{}
		t.entries[key] = entry
	}
	entry.username = username
	entry.lastSeen = t.now()
	entry.active++
	if action != "" {
		entry.action, entry.path = action, shortPath(path)
	}
	return entry
}

// describe sets what a row is doing, once the server accepted the request.
func (t *activityTracker) describe(entry *activityEntry, action, path string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	entry.action, entry.path = action, shortPath(path)
}

// shortPath copies at most activityMaxPath bytes, so a huge request path is
// neither kept in memory nor sent to the panel.
func shortPath(path string) string {
	if len(path) > activityMaxPath {
		path = strings.ToValidUTF8(path[:activityMaxPath], "") + "…"
	}
	return strings.Clone(path)
}

func (t *activityTracker) end(entry *activityEntry) {
	t.mu.Lock()
	defer t.mu.Unlock()
	entry.active--
	entry.lastSeen = t.now()
}

func (t *activityTracker) prune() {
	limit := t.now().Add(-activityWindow)
	for key, entry := range t.entries {
		if entry.active <= 0 && entry.lastSeen.Before(limit) {
			delete(t.entries, key)
		}
	}
}

func (t *activityTracker) makeRoom(userID uint) bool {
	own := 0
	for key := range t.entries {
		if key.userID == userID {
			own++
		}
	}
	if own >= activityMaxPerUser {
		return t.evictIdle(func(key activityKey) bool { return key.userID == userID })
	}
	if len(t.entries) >= activityMaxEntries {
		return t.evictIdle(func(activityKey) bool { return true })
	}
	return true
}

// evictIdle drops the oldest matching row that has no request running.
func (t *activityTracker) evictIdle(match func(activityKey) bool) bool {
	var oldest activityKey
	var found *activityEntry
	for key, entry := range t.entries {
		if entry.active <= 0 && match(key) && (found == nil || entry.lastSeen.Before(found.lastSeen)) {
			oldest, found = key, entry
		}
	}
	if found != nil {
		delete(t.entries, oldest)
	}
	return found != nil
}

func (t *activityTracker) snapshot() []ActivityRecord {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.prune()

	records := make([]ActivityRecord, 0, len(t.entries))
	for key, entry := range t.entries {
		records = append(records, ActivityRecord{
			UserID: key.userID, Username: entry.username, IP: key.ip,
			Action: entry.action, Path: entry.path,
			LastSeen: entry.lastSeen.Unix(), Active: entry.active,
			Received: entry.received.Load(), Sent: entry.sent.Load(),
		})
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].Username != records[j].Username {
			return records[i].Username < records[j].Username
		}
		return records[i].IP < records[j].IP
	})
	return records
}

// requestMeter counts the bytes of one request and, once the requester is
// known, adds them to their row as they flow.
type requestMeter struct {
	http.ResponseWriter
	body  io.ReadCloser
	entry *activityEntry

	// action and path are shown only once the request is seen to be accepted:
	// its body is read, or it gets a non-error response.
	action, path string
	refused      bool
}

func (m *requestMeter) accept() {
	if m.entry != nil && m.action != "" && !m.refused {
		activity.describe(m.entry, m.action, m.path)
		m.action = ""
	}
}

func (m *requestMeter) WriteHeader(status int) {
	if status >= http.StatusBadRequest {
		m.refused = true
	} else {
		m.accept()
	}
	m.ResponseWriter.WriteHeader(status)
}

func newRequestMeter(w http.ResponseWriter, r *http.Request) *requestMeter {
	meter := &requestMeter{ResponseWriter: w, body: r.Body}
	if r.Body != nil && r.Body != http.NoBody {
		r.Body = meter
	}
	return meter
}

func (m *requestMeter) Read(p []byte) (int, error) {
	n, err := m.body.Read(p)
	if m.entry != nil {
		if n > 0 {
			m.accept()
		}
		m.entry.received.Add(int64(n))
	}
	return n, err
}

func (m *requestMeter) Close() error { return m.body.Close() }

func (m *requestMeter) Write(p []byte) (int, error) {
	m.accept()
	n, err := m.ResponseWriter.Write(p)
	if m.entry != nil {
		m.entry.sent.Add(int64(n))
	}
	return n, err
}

func (m *requestMeter) Unwrap() http.ResponseWriter { return m.ResponseWriter }

func (m *requestMeter) Flush() {
	if flusher, ok := m.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// Hijack keeps the command websocket working behind the meter.
func (m *requestMeter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := m.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("connection cannot be hijacked")
	}
	return hijacker.Hijack()
}

func (m *requestMeter) done() {
	if m.entry != nil {
		m.accept()
		activity.end(m.entry)
	}
}

// track attributes the current request to a user (0 for a share visitor).
func (d *data) track(r *http.Request, userID uint, username, action, path string) {
	if d.meter == nil || d.meter.entry != nil {
		return
	}
	d.meter.entry = activity.begin(activityKey{userID, clientIP(r)}, username, "", "")
	d.meter.action, d.meter.path = action, path
}

// requestAction names what an authenticated request does. route is the
// handler's prefix (or the full path) and path what follows it.
func requestAction(method, route, path string) (action, target string) {
	switch route {
	case "/api/resources", "/api/resources/recursive":
		switch method {
		case http.MethodGet:
			return actionBrowse, path
		case http.MethodPost:
			return actionUpload, path
		case http.MethodPut:
			return actionEdit, path
		case http.MethodPatch:
			return actionMove, path
		case http.MethodDelete:
			return actionDelete, path
		}
	case "/api/tus":
		if method == http.MethodDelete {
			return actionDelete, path
		}
		return actionUpload, path
	case "/api/raw", "/api/subtitle":
		return actionDownload, path
	case "/api/search":
		return actionSearch, path
	case "/api/share":
		if method != http.MethodGet {
			return actionShare, path
		}
	}
	return "", ""
}

var activityGetHandler = withAdmin(func(w http.ResponseWriter, r *http.Request, _ *data) (int, error) {
	// The panel polls by itself: it must not keep a forgotten session alive.
	w.Header().Del("X-Renew-Token")
	w.Header().Set("Cache-Control", "no-store")
	return renderJSON(w, r, activity.snapshot())
})

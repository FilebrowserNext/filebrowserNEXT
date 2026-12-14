package fbhttp

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestActivityTrackerKeepsActionAndExpires(t *testing.T) {
	now := time.Unix(1000, 0)
	tracker := newActivityTracker(func() time.Time { return now })
	key := activityKey{1, "203.0.113.5"}

	tracker.end(tracker.begin(key, "alice", actionBrowse, "/docs"))
	tracker.end(tracker.begin(key, "alice", "", ""))

	got := tracker.snapshot()
	if len(got) != 1 || got[0].Action != actionBrowse || got[0].Path != "/docs" || got[0].Active != 0 {
		t.Fatalf("unexpected rows: %+v", got)
	}

	now = now.Add(activityWindow + time.Second)
	if got := tracker.snapshot(); len(got) != 0 {
		t.Fatalf("idle row was not dropped: %+v", got)
	}
}

func TestActivityTrackerKeepsRunningRequestsAndIsBounded(t *testing.T) {
	now := time.Unix(1000, 0)
	tracker := newActivityTracker(func() time.Time { return now })

	tracker.begin(activityKey{1, "a"}, "alice", actionDownload, "/big")
	now = now.Add(2 * activityWindow)
	if got := tracker.snapshot(); len(got) != 1 {
		t.Fatalf("running request was dropped: %+v", got)
	}

	for i := range activityMaxEntries + 50 {
		now = now.Add(time.Millisecond)
		tracker.end(tracker.begin(activityKey{uint(i), "b"}, "", actionBrowse, "/"))
	}
	if len(tracker.entries) > activityMaxEntries {
		t.Fatalf("tracker grew to %d entries", len(tracker.entries))
	}
}

func TestRequestMeterCountsBytes(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("hello"))
	meter := newRequestMeter(httptest.NewRecorder(), r)
	meter.entry = &activityEntry{}

	if _, err := io.ReadAll(r.Body); err != nil {
		t.Fatal(err)
	}
	if _, err := meter.Write([]byte("abc")); err != nil {
		t.Fatal(err)
	}
	if meter.entry.received.Load() != 5 || meter.entry.sent.Load() != 3 {
		t.Fatalf("received=%d sent=%d", meter.entry.received.Load(), meter.entry.sent.Load())
	}
}

func TestRequestAction(t *testing.T) {
	cases := []struct{ method, route, want string }{
		{http.MethodGet, "/api/resources", actionBrowse},
		{http.MethodPatch, "/api/tus", actionUpload},
		{http.MethodGet, "/api/raw", actionDownload},
		{http.MethodPatch, "/api/resources", actionMove},
		{http.MethodGet, "/api/preview", ""},
		{http.MethodPost, "/api/renew", ""},
	}
	for _, c := range cases {
		if got, _ := requestAction(c.method, c.route, "/f"); got != c.want {
			t.Errorf("%s %s: got %q want %q", c.method, c.route, got, c.want)
		}
	}
}

func TestActivityTrackerQuotaAndPathLimit(t *testing.T) {
	now := time.Unix(1000, 0)
	tracker := newActivityTracker(func() time.Time { return now })
	running := tracker.begin(activityKey{7, "first"}, "bob", actionDownload, strings.Repeat("é", 4000))
	for i := range activityMaxPerUser * 2 {
		now = now.Add(time.Millisecond)
		tracker.end(tracker.begin(activityKey{7, time.Duration(i).String()}, "bob", actionBrowse, "/"))
	}
	if len(tracker.entries) != activityMaxPerUser {
		t.Fatalf("one account holds %d rows", len(tracker.entries))
	}
	if tracker.entries[activityKey{7, "first"}] != running {
		t.Fatal("running request was evicted")
	}
	if len(running.path) > activityMaxPath+len("…") {
		t.Fatalf("path kept at %d bytes", len(running.path))
	}
}

func TestRequestMeterHidesRefusedActions(t *testing.T) {
	for status, want := range map[int]string{http.StatusForbidden: "", http.StatusNoContent: actionDelete} {
		r := httptest.NewRequest(http.MethodDelete, "/", http.NoBody)
		meter := newRequestMeter(httptest.NewRecorder(), r)
		meter.entry = &activityEntry{}
		meter.action, meter.path = actionDelete, "/x"
		meter.WriteHeader(status)
		meter.accept()
		if meter.entry.action != want {
			t.Errorf("status %d: action %q", status, meter.entry.action)
		}
	}
}

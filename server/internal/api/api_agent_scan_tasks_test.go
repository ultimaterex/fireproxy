package api

import (
	"context"
	"errors"
	"fireproxy/pkg/scantasks"
	"fireproxy/server/internal/agenthub"
	"fireproxy/server/internal/auth"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type scanSourceFixture struct {
	calls      int
	err        error
	malformed  bool
	generation uint64
	changed    bool
}

func (f *scanSourceFixture) Info() agenthub.AgentInfo {
	return agenthub.AgentInfo{Online: true, ScanTasksV1: true}
}
func (f *scanSourceFixture) ConnectionGeneration() uint64 {
	if f.changed {
		return f.generation + 1
	}
	return f.generation
}
func (f *scanSourceFixture) QueryScanTasks(ctx context.Context) (scantasks.Snapshot, uint64, error) {
	f.calls++
	if _, ok := ctx.Deadline(); !ok {
		panic("missing source deadline")
	}
	s, _ := scantasks.Normalize(scantasks.Raw{Exists: true, TasksPresent: true, SourceBytes: 2, TasksJSON: `{}`}, time.Now())
	if f.malformed {
		s.TasksComplete = false
	}
	return s, f.generation, f.err
}
func TestScanTasksHTTPExplicitReadCoverageAndStrictQuery(t *testing.T) {
	f := &scanSourceFixture{generation: 3}
	server := &Server{ScanTasksSource: f}
	mux := http.NewServeMux()
	server.Routes(mux)
	w := snapshotHTTP(t, mux, "/v1/agent/scan-tasks/capabilities", 200)
	if f.calls != 0 || !strings.Contains(w.Body.String(), `"available":true`) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("capability queried source or cached")
	}
	w = snapshotHTTP(t, mux, "/v1/agent/scan-tasks", 200)
	if f.calls != 1 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), `"tasks_complete":true`) || !strings.Contains(w.Body.String(), `"generation":3`) {
		t.Fatal("read completeness unavailable")
	}
	for _, path := range []string{"/v1/agent/scan-tasks?key=SECRET", "/v1/agent/scan-tasks/capabilities?key=SECRET"} {
		snapshotHTTP(t, mux, path, 400)
	}
	if f.calls != 1 {
		t.Fatal("arbitrary query reached source")
	}
	post := httptest.NewRecorder()
	mux.ServeHTTP(post, httptest.NewRequest("POST", "/v1/agent/scan-tasks", nil))
	if post.Code != 405 {
		t.Fatal("write route exposed")
	}
}
func TestScanTasksHTTPFailuresNeverBecomeEmpty(t *testing.T) {
	for _, tc := range []struct {
		err                error
		malformed, changed bool
		code               int
	}{{err: agenthub.ErrScanTasksOffline, code: 503}, {err: agenthub.ErrScanTasksUnsupported, code: 503}, {err: agenthub.ErrScanTasksBusy, code: 409}, {err: agenthub.ErrScanTasksTimeout, code: 504}, {err: errors.New("SECRET raw error"), code: 502}, {malformed: true, code: 502}, {changed: true, code: 503}} {
		f := &scanSourceFixture{generation: 1, err: tc.err, malformed: tc.malformed, changed: tc.changed}
		server := &Server{ScanTasksSource: f}
		mux := http.NewServeMux()
		server.Routes(mux)
		w := snapshotHTTP(t, mux, "/v1/agent/scan-tasks", tc.code)
		if strings.Contains(w.Body.String(), "SECRET") || strings.Contains(w.Body.String(), `"tasks_complete":true`) {
			t.Fatal("failure leaked or became empty")
		}
	}
}
func TestScanTaskRoutesRequireBrowserAuthentication(t *testing.T) {
	mux := http.NewServeMux()
	(&Server{}).Routes(mux)
	handler := (&auth.Middleware{}).Handler(mux)
	for _, path := range []string{"/v1/agent/scan-tasks", "/v1/agent/scan-tasks/capabilities"} {
		snapshotHTTP(t, handler, path, 401)
	}
}

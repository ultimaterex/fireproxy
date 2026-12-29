package api

import (
	"context"
	"errors"
	"fireproxy/pkg/alarmarchive"
	"fireproxy/pkg/sourceidentity"
	"fireproxy/server/internal/agenthub"
	"fireproxy/server/internal/auth"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type archiveSourceFixture struct {
	calls      int
	err        error
	malformed  bool
	generation uint64
	changed    bool
}

func (f *archiveSourceFixture) Info() agenthub.AgentInfo {
	return agenthub.AgentInfo{Online: true, AlarmArchiveV1: true}
}
func (f *archiveSourceFixture) ConnectionGeneration() uint64 {
	if f.changed {
		return f.generation + 1
	}
	return f.generation
}
func (f *archiveSourceFixture) QueryAlarmArchive(ctx context.Context) (alarmarchive.Snapshot, uint64, error) {
	f.calls++
	if _, ok := ctx.Deadline(); !ok {
		panic("missing source deadline")
	}
	s, _ := alarmarchive.Normalize(alarmarchive.Raw{Exists: true, Count: 1, Records: []alarmarchive.RawRecord{{ID: "1", Score: 1700000000}}, SourceIdentity: &sourceidentity.Raw{}}, time.Now())
	if f.malformed {
		s.Count = 2
	}
	return s, f.generation, f.err
}
func TestAlarmArchiveHTTPExplicitReadCoverageAndStrictQuery(t *testing.T) {
	f := &archiveSourceFixture{generation: 3}
	server := &Server{AlarmArchiveSource: f}
	mux := http.NewServeMux()
	server.Routes(mux)
	w := snapshotHTTP(t, mux, "/v1/agent/alarm-archive/capabilities", 200)
	if f.calls != 0 || !strings.Contains(w.Body.String(), `"available":true`) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("capability queried source or cached")
	}
	w = snapshotHTTP(t, mux, "/v1/agent/alarm-archive", 200)
	if strings.Contains(w.Body.String(), "source_identity") {
		t.Fatal("source identity leaked")
	}
	if f.calls != 1 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), `"coverage":"retained_archive_membership"`) || !strings.Contains(w.Body.String(), `"generation":3`) {
		t.Fatal("read completeness unavailable")
	}
	for _, path := range []string{"/v1/agent/alarm-archive?key=SECRET", "/v1/agent/alarm-archive/capabilities?key=SECRET"} {
		snapshotHTTP(t, mux, path, 400)
	}
	if f.calls != 1 {
		t.Fatal("arbitrary query reached source")
	}
	post := httptest.NewRecorder()
	mux.ServeHTTP(post, httptest.NewRequest("POST", "/v1/agent/alarm-archive", nil))
	if post.Code != 405 {
		t.Fatal("write route exposed")
	}
}
func TestAlarmArchiveHTTPFailuresNeverBecomeEmpty(t *testing.T) {
	for _, tc := range []struct {
		err                error
		malformed, changed bool
		code               int
	}{{err: agenthub.ErrAlarmArchiveOffline, code: 503}, {err: agenthub.ErrAlarmArchiveUnsupported, code: 503}, {err: agenthub.ErrAlarmArchiveBusy, code: 409}, {err: agenthub.ErrAlarmArchiveTimeout, code: 504}, {err: errors.New("SECRET raw error"), code: 502}, {malformed: true, code: 502}, {changed: true, code: 503}} {
		f := &archiveSourceFixture{generation: 1, err: tc.err, malformed: tc.malformed, changed: tc.changed}
		server := &Server{AlarmArchiveSource: f}
		mux := http.NewServeMux()
		server.Routes(mux)
		w := snapshotHTTP(t, mux, "/v1/agent/alarm-archive", tc.code)
		if strings.Contains(w.Body.String(), "SECRET") || strings.Contains(w.Body.String(), `"coverage":"retained_archive_membership"`) {
			t.Fatal("failure leaked or became empty")
		}
	}
}
func TestAlarmArchiveRoutesRequireBrowserAuthentication(t *testing.T) {
	mux := http.NewServeMux()
	(&Server{}).Routes(mux)
	handler := (&auth.Middleware{}).Handler(mux)
	for _, path := range []string{"/v1/agent/alarm-archive", "/v1/agent/alarm-archive/capabilities"} {
		snapshotHTTP(t, handler, path, 401)
	}
}

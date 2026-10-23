package api

import (
	"context"
	"encoding/json"
	"errors"
	"fireproxy/pkg/flowread"
	"fireproxy/server/internal/agenthub"
	"fireproxy/server/internal/auth"
	"fireproxy/server/internal/flowcache"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type snapshotSourceFixture struct {
	generation uint64
	calls      int
	err        error
	info       agenthub.AgentInfo
}

func (f *snapshotSourceFixture) ConnectionGeneration() uint64 { return f.generation }
func (f *snapshotSourceFixture) Info() agenthub.AgentInfo     { return f.info }
func (f *snapshotSourceFixture) QueryFlows(_ context.Context, q flowread.Query) (flowread.Snapshot, uint64, error) {
	f.calls++
	if f.err != nil {
		return flowread.Snapshot{}, 0, f.err
	}
	oldest := float64(1500)
	s := flowread.Snapshot{Query: q, CapturedAt: 2001000, Coverage: "retained-global-feeds", RawCount: 51, Feeds: []flowread.FeedCoverage{{Outcome: "observed", Retained: 51, WindowCount: 51, Oldest: &oldest}, {Outcome: "blocked", Retained: 1, WindowCount: 0, Oldest: &oldest}}}
	for i := 0; i < 51; i++ {
		s.Records = append(s.Records, flowread.Record{ID: fmt.Sprintf("%064x", i+1), Timestamp: 1500, Outcome: "observed", Protocol: "tcp", DeviceIP: "192.0.2.1", Peer: "203.0.113.1"})
	}
	return s, f.generation, nil
}
func snapshotHTTP(t *testing.T, handler http.Handler, path string, code int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	if w.Code != code {
		t.Fatalf("%s: status %d, want %d: %s", path, w.Code, code, w.Body.String())
	}
	return w
}
func TestFlowSnapshotHTTPCapturePagesAndGeneration(t *testing.T) {
	source := &snapshotSourceFixture{generation: 1, info: agenthub.AgentInfo{Online: true, FlowSnapshotV1: true}}
	server := &Server{FlowSource: source}
	mux := http.NewServeMux()
	server.Routes(mux)
	w := snapshotHTTP(t, mux, "/v1/agent/flows/snapshot?scope=network&outcome=all&begin=1000000&end=2000000", 200)
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("capture cacheable")
	}
	var page flowcache.Page
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Records) != 25 || page.Summary.Rows != 51 || page.NextCursor == "" {
		t.Fatal("incomplete initial page")
	}
	base := "/v1/flows/snapshots/" + page.Snapshot.ID
	snapshotHTTP(t, mux, base+"?cursor="+page.NextCursor, 200)
	snapshotHTTP(t, mux, base+"?q=udp&cursor="+page.NextCursor, 400)
	snapshotHTTP(t, mux, base+"/all", 200)
	snapshotHTTP(t, mux, base+"/records/"+page.Records[0].ID, 200)
	snapshotHTTP(t, mux, base+"?limit=11", 400)
	if source.calls != 1 {
		t.Fatal("cached navigation reread source")
	}
	source.generation++
	snapshotHTTP(t, mux, base, 410)
	snapshotHTTP(t, mux, base, 410)
}
func TestFlowSnapshotHTTPValidationAndSanitizedErrors(t *testing.T) {
	source := &snapshotSourceFixture{generation: 1}
	server := &Server{FlowSource: source}
	mux := http.NewServeMux()
	server.Routes(mux)
	snapshotHTTP(t, mux, "/v1/agent/flows/snapshot?begin=bad&end=2000000", 400)
	if source.calls != 0 {
		t.Fatal("invalid query reached source")
	}
	for _, tc := range []struct {
		err    error
		status int
		reason string
	}{{flowread.ErrLimit, 422, "snapshot-limit"}, {agenthub.ErrFlowOffline, 503, "agent-offline"}, {agenthub.ErrFlowUnsupported, 503, "agent-upgrade-required"}, {agenthub.ErrFlowBusy, 409, "snapshot-busy"}, {agenthub.ErrFlowTimeout, 504, "snapshot-timeout"}, {flowread.ErrUnavailable, 502, "feeds-unavailable"}, {errors.New("secret Redis address"), 502, "incomplete"}} {
		source.err = tc.err
		w := snapshotHTTP(t, mux, "/v1/agent/flows/snapshot?scope=network&outcome=all&begin=1000000&end=2000000", tc.status)
		if !strings.Contains(w.Body.String(), tc.reason) || strings.Contains(w.Body.String(), "secret") {
			t.Fatal("unsafe error", w.Body.String())
		}
	}
}
func TestFlowSnapshotRoutesRequireBrowserAuthentication(t *testing.T) {
	server := &Server{}
	mux := http.NewServeMux()
	server.Routes(mux)
	middleware := (&auth.Middleware{}).Handler(mux)
	for _, path := range []string{"/v1/agent/flows/capabilities", "/v1/agent/flows/snapshot", "/v1/flows/snapshots/test", "/v1/flows/snapshots/test/all", "/v1/flows/snapshots/test/records/test"} {
		snapshotHTTP(t, middleware, path, 401)
	}
}

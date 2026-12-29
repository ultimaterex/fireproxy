package api

import (
	"context"
	"encoding/json"
	"errors"
	"fireproxy/pkg/eventread"
	"fireproxy/server/internal/agenthub"
	"fireproxy/server/internal/auth"
	"fireproxy/server/internal/eventcache"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

type eventSnapshotSourceFixture struct {
	generation uint64
	calls      int
	err        error
	info       agenthub.AgentInfo
	malformed  bool
}

func (f *eventSnapshotSourceFixture) ConnectionGeneration() uint64 { return f.generation }
func (f *eventSnapshotSourceFixture) Info() agenthub.AgentInfo     { return f.info }
func (f *eventSnapshotSourceFixture) QueryEvents(_ context.Context, q eventread.Query) (eventread.Snapshot, uint64, error) {
	f.calls++
	if f.err != nil {
		return eventread.Snapshot{}, 0, f.err
	}
	snapshot := eventread.Snapshot{Query: q, CapturedAt: 2001000, Coverage: "retained-members", RetainedCount: 57, WindowCount: 57, RawCount: 57, Oldest: 1500, Newest: 1500, Records: []eventread.Record{}}
	for i := 0; i < 57; i++ {
		snapshot.Records = append(snapshot.Records, eventread.Record{ID: fmt.Sprintf("%064x", i+1), Timestamp: 1500, Category: "state", Kind: "wan_conn", Target: "synthetic-wan"})
	}
	if f.malformed {
		snapshot.WindowCount++
	}
	return snapshot, f.generation, nil
}
func TestEventSnapshotRegisteredRoutesCaptureFreezePageDetailAndGeneration(t *testing.T) {
	source := &eventSnapshotSourceFixture{generation: 1, info: agenthub.AgentInfo{Online: true, EventSnapshotV1: true}}
	server := &Server{EventSource: source}
	mux := http.NewServeMux()
	server.Routes(mux)
	capability := snapshotHTTP(t, mux, "/v1/event-snapshots/capabilities", 200)
	if !strings.Contains(capability.Body.String(), `"available":true`) || source.calls != 0 {
		t.Fatal("capability query captured source or omitted advertised support")
	}
	response := snapshotHTTP(t, mux, "/v1/event-snapshots/capture?source=system&scope=retained", 200)
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("event capture cacheable")
	}
	var page eventcache.Page
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Records) != 25 || page.Summary.Rows != 57 || page.Snapshot.RawCount != 57 || page.Snapshot.Query.Scope != "retained" || page.NextCursor == "" {
		t.Fatalf("incomplete frozen capture %+v", page)
	}
	base := "/v1/event-snapshots/" + page.Snapshot.ID
	response = snapshotHTTP(t, mux, base+"/page?cursor="+page.NextCursor, 200)
	var second eventcache.Page
	_ = json.Unmarshal(response.Body.Bytes(), &second)
	if second.Offset != 25 || second.Summary.Rows != 57 || second.Records[0].ID == page.Records[0].ID {
		t.Fatal("paging changed summary or repeated equal-score row")
	}
	snapshotHTTP(t, mux, base+"/page?q=dns&cursor="+page.NextCursor, 400)
	snapshotHTTP(t, mux, base+"/page?limit=10&cursor="+page.NextCursor, 400)
	snapshotHTTP(t, mux, base+"/page?limit=11", 400)
	snapshotHTTP(t, mux, base+"/all", 200)
	snapshotHTTP(t, mux, base+"/records/"+page.Records[0].ID, 200)
	snapshotHTTP(t, mux, base+"/records/"+strings.Repeat("f", 64), 410)
	if source.calls != 1 {
		t.Fatal("frozen page/detail reread live source")
	}
	source.generation++
	snapshotHTTP(t, mux, base+"/page", 410)
	snapshotHTTP(t, mux, base+"/all", 410)
}
func TestEventSnapshotValidationOverflowAndFailureNeverBecomeEmptySuccess(t *testing.T) {
	source := &eventSnapshotSourceFixture{generation: 1}
	server := &Server{EventSource: source}
	mux := http.NewServeMux()
	server.Routes(mux)
	for _, query := range []string{"source=arbitrary:key&scope=retained", "source=system&scope=retained&begin=0", "source=system&scope=window&begin=bad&end=2000000", "source=system&scope=window&begin=2000000&end=1000000", "source=system&scope=retained&key=event:log", "source=system&scope=retained&source=activity"} {
		snapshotHTTP(t, mux, "/v1/event-snapshots/capture?"+query, 400)
	}
	if source.calls != 0 {
		t.Fatal("invalid query reached source")
	}
	for _, test := range []struct {
		err    error
		status int
		reason string
	}{{eventread.ErrLimit, 422, "snapshot-limit"}, {eventread.ErrUnavailable, 502, "feeds-unavailable"}, {agenthub.ErrEventOffline, 503, "agent-offline"}, {agenthub.ErrEventUnsupported, 503, "agent-upgrade-required"}, {agenthub.ErrEventBusy, 409, "snapshot-busy"}, {agenthub.ErrEventTimeout, 504, "snapshot-timeout"}, {errors.New("SECRET Redis address"), 502, "incomplete"}} {
		source.err = test.err
		response := snapshotHTTP(t, mux, "/v1/event-snapshots/capture?source=system&scope=retained", test.status)
		if !strings.Contains(response.Body.String(), test.reason) || strings.Contains(response.Body.String(), "SECRET") {
			t.Fatalf("unsafe source error %s", response.Body.String())
		}
	}
	source.err = nil
	source.malformed = true
	snapshotHTTP(t, mux, "/v1/event-snapshots/capture?source=system&scope=retained", 502)
}
func TestEventSnapshotCapabilitiesNeverInventAgentSupport(t *testing.T) {
	source := &eventSnapshotSourceFixture{generation: 1}
	server := &Server{EventSource: source}
	mux := http.NewServeMux()
	server.Routes(mux)
	for _, info := range []agenthub.AgentInfo{{}, {Online: true}} {
		source.info = info
		response := snapshotHTTP(t, mux, "/v1/event-snapshots/capabilities", 200)
		if !strings.Contains(response.Body.String(), `"available":false`) {
			t.Fatal("absent source capability became available")
		}
	}
	if source.calls != 0 {
		t.Fatal("capability observation requested source data")
	}
}
func TestEventSnapshotRoutesRequireBrowserAuthentication(t *testing.T) {
	server := &Server{}
	mux := http.NewServeMux()
	server.Routes(mux)
	protected := (&auth.Middleware{}).Handler(mux)
	for _, path := range []string{"/v1/event-snapshots/capabilities", "/v1/event-snapshots/capture?source=system&scope=retained", "/v1/event-snapshots/test/page", "/v1/event-snapshots/test/all", "/v1/event-snapshots/test/records/test"} {
		snapshotHTTP(t, protected, path, 401)
	}
}

func TestEventSnapshotRegisteredRoutesRejectUnknownOrRepeatedQueries(t *testing.T) {
	source := &eventSnapshotSourceFixture{generation: 1}
	server := &Server{EventSource: source}
	mux := http.NewServeMux()
	server.Routes(mux)
	for _, path := range []string{"/v1/event-snapshots/capabilities?source=system", "/v1/event-snapshots/capabilities?x=1&x=2", "/v1/event-snapshots/test/page?key=event:log", "/v1/event-snapshots/test/page?q=first&q=second", "/v1/event-snapshots/test/page?limit=25&limit=100", "/v1/event-snapshots/test/all?cursor=anything", "/v1/event-snapshots/test/records/test?source=system"} {
		snapshotHTTP(t, mux, path, 400)
	}
	if source.calls != 0 {
		t.Fatal("invalid registered query reached source")
	}
}

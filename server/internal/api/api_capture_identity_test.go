package api_test

import (
	"context"
	"encoding/json"
	"fireproxy/pkg/eventread"
	"fireproxy/pkg/scantasks"
	"fireproxy/pkg/sourceidentity"
	"fireproxy/server/internal/agenthub"
	"fireproxy/server/internal/api"
	"fireproxy/server/internal/eventcache"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type captureIdentitySource struct {
	capable    bool
	gid        string
	generation uint64
	after      func()
	query      eventread.Query
}

func (f *captureIdentitySource) Info() agenthub.AgentInfo {
	return agenthub.AgentInfo{Online: true, EventSnapshotV1: true, ScanTasksV1: true, EventSourceIdentityV1: f.capable, ScanSourceIdentityV1: f.capable}
}
func (f *captureIdentitySource) ConnectionGeneration() uint64 { return f.generation }
func (f *captureIdentitySource) identity(ts int64) *sourceidentity.Snapshot {
	if f.gid == "MISSING" {
		return nil
	}
	digest, _ := sourceidentity.Digest(f.gid)
	return &sourceidentity.Snapshot{Source: sourceidentity.Source, CapturedAt: ts, State: "reported", SourceBytes: int64(len(f.gid)), Digest: digest}
}
func (f *captureIdentitySource) QueryScanTasks(context.Context) (scantasks.Snapshot, uint64, error) {
	s, _ := scantasks.Normalize(scantasks.Raw{Exists: true, TasksPresent: true, SourceBytes: 2, TasksJSON: `{}`}, time.Now())
	s.SourceIdentity = f.identity(s.CapturedAt)
	capturedGeneration := f.generation
	if f.after != nil {
		f.after()
	}
	return s, capturedGeneration, nil
}
func (f *captureIdentitySource) QueryEvents(_ context.Context, q eventread.Query) (eventread.Snapshot, uint64, error) {
	f.query = q
	s := eventread.Snapshot{Query: q, CapturedAt: 2001000, Coverage: "retained-members", RetainedCount: 1, WindowCount: 1, RawCount: 1, Oldest: 1500, Newest: 1500, Records: []eventread.Record{{ID: strings.Repeat("a", 64), Timestamp: 1500, Category: "state", Kind: "wan_conn"}}}
	s.SourceIdentity = f.identity(s.CapturedAt)
	capturedGeneration := f.generation
	if f.after != nil {
		f.after()
	}
	return s, capturedGeneration, nil
}
func TestAtomicCaptureAPIComparisonPrivacyAndControllerLease(t *testing.T) {
	for _, source := range []string{"events", "scan"} {
		for _, mode := range []string{"match", "mismatch", "old-agent", "old-invalid", "missing-identity", "pairing-change", "agent-change", "zero-generation"} {
			t.Run(source+mode, func(t *testing.T) {
				svc := mspAPIService(t)
				gid := "00000000-0000-0000-0000-000000000001"
				f := &captureIdentitySource{gid: gid, generation: 1, capable: true}
				expected := "match"
				switch mode {
				case "zero-generation":
					f.generation = 0
				case "mismatch":
					f.gid = "another-router"
					expected = "mismatch"
				case "old-agent", "old-invalid":
					f.capable = false
					if mode == "old-invalid" {
						f.gid = ""
					}
					expected = "unknown"
				case "missing-identity":
					f.gid = "MISSING"
				case "pairing-change":
					f.after = func() { svc.Unpair() }
					expected = "unknown"
				case "agent-change":
					f.after = func() { f.generation++ }
				}
				server := &api.Server{FWApp: svc, EventSource: f, ScanTasksSource: f}
				mux := http.NewServeMux()
				server.Routes(mux)
				path := "/v1/agent/scan-tasks"
				if source == "events" {
					path = "/v1/event-snapshots/capture?source=system&scope=retained"
				}
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
				if mode == "zero-generation" {
					want := 503
					if source == "events" {
						want = 502
					}
					if w.Code != want {
						t.Fatal(w.Code, w.Body.String())
					}
					return
				}
				if mode == "missing-identity" {
					if w.Code != 502 {
						t.Fatal(w.Code, w.Body.String())
					}
					return
				}
				if mode == "agent-change" {
					if w.Code != 503 {
						t.Fatal(w.Code, w.Body.String())
					}
					return
				}
				if source == "events" && mode == "pairing-change" {
					if w.Code != 410 {
						t.Fatal(w.Code, w.Body.String())
					}
					return
				}
				digest, _ := sourceidentity.Digest(f.gid)
				body := w.Body.String()
				if w.Code != 200 || !strings.Contains(body, `"state":"`+expected+`"`) || digest != "" && strings.Contains(body, digest) || strings.Contains(body, gid) || strings.Contains(body, "source_identity") {
					t.Fatal(w.Code, body)
				}
				if source == "events" {
					var page eventcache.Page
					if json.Unmarshal(w.Body.Bytes(), &page) != nil {
						t.Fatal(body)
					}
					svc.Unpair()
					for _, suffix := range []string{"/page", "/all", "/records/" + strings.Repeat("a", 64)} {
						w = httptest.NewRecorder()
						mux.ServeHTTP(w, httptest.NewRequest("GET", "/v1/event-snapshots/"+page.Snapshot.ID+suffix, nil))
						if w.Code != 410 {
							t.Fatal("paired lease survived", suffix, w.Code, w.Body.String())
						}
					}
				}
			})
		}
	}
}

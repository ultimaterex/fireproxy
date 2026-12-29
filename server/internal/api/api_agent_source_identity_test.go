package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"fireproxy/pkg/sourceidentity"
	"fireproxy/server/internal/agenthub"
	"fireproxy/server/internal/api"
	"fireproxy/server/internal/auth"
)

type identityAPISource struct {
	calls      int
	gid        string
	generation uint64
	capable    bool
}

func (f *identityAPISource) Info() agenthub.AgentInfo {
	return agenthub.AgentInfo{Online: true, SourceIdentityV1: f.capable}
}
func (f *identityAPISource) ConnectionGeneration() uint64 { return f.generation }
func (f *identityAPISource) QuerySourceIdentity(context.Context) (sourceidentity.Snapshot, uint64, error) {
	f.calls++
	digest, _ := sourceidentity.Digest(f.gid)
	return sourceidentity.Snapshot{Source: sourceidentity.Source, CapturedAt: time.Now().UnixMilli(), State: "reported", SourceBytes: int64(len(f.gid)), Digest: digest}, f.generation, nil
}

func TestSourceIdentityAPIPrivacyAuthenticationAndExplicitRead(t *testing.T) {
	gid := "00000000-0000-0000-0000-000000000001"
	source := &identityAPISource{gid: gid, generation: 1, capable: true}
	server := &api.Server{FWApp: mspAPIService(t), SourceIdentitySource: source}
	mux := http.NewServeMux()
	server.Routes(mux)
	call := func(handler http.Handler, method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		handler.ServeHTTP(r, httptest.NewRequest(method, path, nil))
		return r
	}
	const path = "/v1/agent/source-identity"
	if got := call(mux, "GET", path+"?gid=other"); got.Code != 400 || source.calls != 0 {
		t.Fatal("arbitrary source accepted")
	}
	if got := call((&auth.Middleware{}).Handler(mux), "GET", path); got.Code != 401 || source.calls != 0 {
		t.Fatal("unauthenticated read")
	}
	got := call(mux, "GET", path)
	digest, _ := sourceidentity.Digest(gid)
	if got.Code != 200 || got.Header().Get("Cache-Control") != "no-store" || !strings.Contains(got.Body.String(), `"state":"match"`) || strings.Contains(got.Body.String(), gid) || strings.Contains(got.Body.String(), digest) {
		t.Fatalf("private result %d %s", got.Code, got.Body.String())
	}
	var response map[string]any
	if json.Unmarshal(got.Body.Bytes(), &response) != nil || response["reason"] != "reported-identifiers-equal" {
		t.Fatal("wrong result")
	}
	source.gid = "different"
	got = call(mux, "GET", path)
	if !strings.Contains(got.Body.String(), `"state":"mismatch"`) {
		t.Fatal("mismatch lost")
	}
	source.capable = false
	before := source.calls
	got = call(mux, "GET", path)
	if !strings.Contains(got.Body.String(), "agent-upgrade-required") || source.calls != before {
		t.Fatal("old agent queried")
	}
	if got := call(mux, "POST", path); got.Code != 405 || source.calls != before {
		t.Fatal("write route exposed")
	}
}

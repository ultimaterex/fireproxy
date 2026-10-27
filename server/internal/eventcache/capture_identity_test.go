package eventcache

import (
	"encoding/json"
	"errors"
	"fireproxy/pkg/sourceidentity"
	"fireproxy/server/internal/fwapp"
	"strings"
	"testing"
	"time"
)

func TestBoundCaptureSanitizesAgentDigestAndInvalidatesEveryRead(t *testing.T) {
	for _, method := range []string{"page", "all", "detail"} {
		t.Run(method, func(t *testing.T) {
			store := fixtureStore(t)
			snapshot := fixtureSnapshot(t, 2)
			digest, _ := sourceidentity.Digest("private-agent-id")
			snapshot.SourceIdentity = &sourceidentity.Snapshot{Source: sourceidentity.Source, CapturedAt: snapshot.CapturedAt, State: "reported", SourceBytes: 16, Digest: digest}
			current := true
			binding := fwapp.SourceIdentityComparison{State: "match", Reason: "captured-identifiers-equal", AgentGeneration: 1, ReadAt: time.Now().Format(time.RFC3339Nano)}
			id, e := store.PutBound(snapshot, 1, binding, func() bool { return current })
			if e != nil {
				t.Fatal(e)
			}
			if store.sessions[id].data.SourceIdentity != nil {
				t.Fatal("agent digest retained in cache")
			}
			page, e := store.Page(id, 1, "", "", 25)
			raw, _ := json.Marshal(page)
			if e != nil || strings.Contains(string(raw), digest) || !strings.Contains(string(raw), `"capture_binding"`) {
				t.Fatal(string(raw), e)
			}

			all, e := store.All(id, 1)
			if e != nil || all.Snapshot.CaptureBinding != binding {
				t.Fatal("all loses capture binding", e)
			}
			detail, e := store.Detail(id, snapshot.Records[0].ID, 1)
			if e != nil || detail.Snapshot.CaptureBinding != binding {
				t.Fatal("detail loses capture binding", e)
			}
			filtered, e := store.Page(id, 1, "dns_state", "", 25)
			if e != nil || filtered.Snapshot.CaptureBinding != binding {
				t.Fatal("filtered summary loses capture binding", e)
			}
			current = false
			switch method {
			case "page":
				_, e = store.Page(id, 1, "", "", 25)
			case "all":
				_, e = store.All(id, 1)
			case "detail":
				_, e = store.Detail(id, snapshot.Records[0].ID, 1)
			}
			if !errors.Is(e, ErrSourceChanged) || store.sessions[id] != nil {
				t.Fatal("controller scope change retained cache", e)
			}
		})
	}
}
func TestBoundCacheRejectsForgedOrUnguardedComparison(t *testing.T) {
	store := fixtureStore(t)
	binding := fwapp.SourceIdentityComparison{State: "match", Reason: "captured-identifiers-equal", AgentGeneration: 1, ReadAt: time.Now().Format(time.RFC3339Nano)}
	if _, e := store.PutBound(fixtureSnapshot(t, 2), 1, binding, nil); e == nil {
		t.Fatal("matched lease without guard")
	}
	binding.AgentGeneration = 2
	if _, e := store.PutBound(fixtureSnapshot(t, 2), 1, binding, func() bool { return true }); e == nil {
		t.Fatal("comparison generation differs from captured generation")
	}
	binding.State = "unknown"
	binding.Reason = "private-digest"
	if _, e := store.PutBound(fixtureSnapshot(t, 2), 1, binding, nil); e == nil {
		t.Fatal("arbitrary reason cached")
	}
}

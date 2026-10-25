package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fireproxy/server/internal/fwapp"
	"fireproxy/server/internal/store"
)

func TestHostPolicyRefreshFailureIsNotSuccessfulHistoryOrRequestedCache(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	fail := false
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		if fail {
			return nil, errors.New("synthetic read unavailable")
		}
		return json.RawMessage(`{"hosts":[{"mac":"02:00:00:00:00:01","policy":{"monitor":true,"_note":"Original note"}}],"policyRules":[]}`), nil
	})
	if _, err := svc.RefreshRules(context.Background()); err != nil {
		t.Fatal(err)
	}
	before, _ := svc.LookupHostPolicy("02:00:00:00:00:01")
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
		if kind != fwapp.MTypeSet || data["item"] != "policy" || target != "02:00:00:00:00:01" {
			t.Fatal("unexpected operation")
		}
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	_, mux, p := fwAppHistServer(t, svc, nil)
	fail = true
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/fw-app/hosts/policy", strings.NewReader(`{"mac":"02:00:00:00:00:01","baseline":{"mac":"02:00:00:00:00:01","monitor":true,"note":"Original note","known":{"monitor":true,"note":true}},"monitor":false,"note":"Unconfirmed requested note"}`)))
	if rr.Code != 502 || writes != 0 || !strings.Contains(rr.Body.String(), "no change was submitted") || strings.Contains(rr.Body.String(), `"policy":`) {
		t.Fatalf("uncertain result %d %s writes %d", rr.Code, rr.Body.String(), writes)
	}
	after, _ := svc.LookupHostPolicy("02:00:00:00:00:01")
	if after.Monitor != before.Monitor || after.Note != before.Note {
		t.Fatalf("requested values overlaid cache: %+v", after)
	}
	rows, err := p.QueryControlEvents(store.ControlEventQuery{Scheme: "firewalla", Action: "host.policy", Limit: 10})
	if err != nil || len(rows) != 1 || rows[0].Result != "502" || rows[0].AfterJSON != "" {
		t.Fatalf("uncertain write marked successful: %+v %v", rows, err)
	}
}

func applyHostPolicyTestWrite(t *testing.T, raw []byte, target string, values map[string]any) []byte {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	for _, row := range root["hosts"].([]any) {
		host := row.(map[string]any)
		if host["mac"] != target {
			continue
		}
		policy, _ := host["policy"].(map[string]any)
		if policy == nil {
			policy = map[string]any{}
			host["policy"] = policy
		}
		for key, value := range values {
			policy[key] = value
		}
	}
	out, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHostPolicyStaleRefreshIsNotSuccessfulHistoryOrRequestedCache(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	fail := false // refresh succeeds but reports the original source state
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		if fail {
			return nil, errors.New("synthetic read unavailable")
		}
		return json.RawMessage(`{"hosts":[{"mac":"02:00:00:00:00:01","policy":{"monitor":true,"_note":"Original note"}}],"policyRules":[]}`), nil
	})
	if _, err := svc.RefreshRules(context.Background()); err != nil {
		t.Fatal(err)
	}
	before, _ := svc.LookupHostPolicy("02:00:00:00:00:01")
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
		if kind != fwapp.MTypeSet || data["item"] != "policy" || target != "02:00:00:00:00:01" {
			t.Fatal("unexpected operation")
		}
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	_, mux, p := fwAppHistServer(t, svc, nil)
	fail = false
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/fw-app/hosts/policy", strings.NewReader(`{"mac":"02:00:00:00:00:01","baseline":{"mac":"02:00:00:00:00:01","monitor":true,"note":"Original note","known":{"monitor":true,"note":true}},"monitor":false,"note":"Unconfirmed requested note"}`)))
	if rr.Code != 502 || writes != 1 || !strings.Contains(rr.Body.String(), "could not be confirmed") || strings.Contains(rr.Body.String(), `"policy":`) {
		t.Fatalf("uncertain result %d %s writes %d", rr.Code, rr.Body.String(), writes)
	}
	after, _ := svc.LookupHostPolicy("02:00:00:00:00:01")
	if after.Monitor != before.Monitor || after.Note != before.Note {
		t.Fatalf("requested values overlaid cache: %+v", after)
	}
	rows, err := p.QueryControlEvents(store.ControlEventQuery{Scheme: "firewalla", Action: "host.policy", Limit: 10})
	if err != nil || len(rows) != 1 || rows[0].Result != "502" || rows[0].AfterJSON != "" {
		t.Fatalf("uncertain write marked successful: %+v %v", rows, err)
	}
}

func TestHostPolicyExplicitReloadForcesReadAndDoesNotWrite(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	reads, writes := 0, 0
	fail := false
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		reads++
		if fail {
			return nil, errors.New("unavailable")
		}
		return json.RawMessage(`{"hosts":[{"mac":"02:00:00:00:00:01","policy":{"monitor":true}}]}`), nil
	})
	svc.SetSendFn(func(context.Context, fwapp.Creds, string, map[string]any, string) (json.RawMessage, error) {
		writes++
		return nil, errors.New("unexpected write")
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	for _, tc := range []struct {
		query         string
		status, reads int
		fail          bool
	}{
		{"", 200, 1, false}, {"", 200, 1, false}, {"&refresh=1", 200, 2, false}, {"&refresh=1", 502, 3, true},
	} {
		fail = tc.fail
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/fw-app/hosts/policy?mac=02:00:00:00:00:01"+tc.query, nil))
		if rr.Code != tc.status || reads != tc.reads || writes != 0 {
			t.Fatalf("status=%d reads=%d writes=%d", rr.Code, reads, writes)
		}
	}
}

func TestHostPolicyChangedBaselineReturnsConflictWithoutSubmitting(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	writes := 0
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		return json.RawMessage(`{"hosts":[{"mac":"02:00:00:00:00:01","policy":{"monitor":false}}]}`), nil
	})
	svc.SetSendFn(func(context.Context, fwapp.Creds, string, map[string]any, string) (json.RawMessage, error) {
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	_, mux, p := fwAppHistServer(t, svc, nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/fw-app/hosts/policy", strings.NewReader(`{"mac":"02:00:00:00:00:01","baseline":{"mac":"02:00:00:00:00:01","known":{"monitor":true},"monitor":true},"monitor":false}`)))
	if rr.Code != 409 || writes != 0 || !strings.Contains(rr.Body.String(), "no change was submitted") {
		t.Fatalf("status=%d writes=%d body=%s", rr.Code, writes, rr.Body.String())
	}
	rows, err := p.QueryControlEvents(store.ControlEventQuery{Scheme: "firewalla", Action: "host.policy", Limit: 10})
	if err != nil || len(rows) != 1 || rows[0].Result != "409" || rows[0].AfterJSON != "" {
		t.Fatalf("history=%+v err=%v", rows, err)
	}
}

func TestHostPolicyMissingBaselineCannotFetchOrSubmit(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	calls := 0
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		calls++
		return nil, errors.New("unexpected read")
	})
	svc.SetSendFn(func(context.Context, fwapp.Creds, string, map[string]any, string) (json.RawMessage, error) {
		calls++
		return nil, errors.New("unexpected write")
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/fw-app/hosts/policy", strings.NewReader(`{"mac":"02:00:00:00:00:01","monitor":false}`)))
	if rr.Code != 400 || calls != 0 || !strings.Contains(rr.Body.String(), "baseline required") {
		t.Fatalf("status=%d calls=%d body=%s", rr.Code, calls, rr.Body.String())
	}
}

package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fireproxy/server/internal/fwapp"
)

func TestProtectionScopesAPIExactTargetPreservationAndHistory(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	policy := map[string]any{"safeSearch": map[string]any{"state": false, "future": "SECRET"}, "adblock": nil, "ssh": "SECRET_SSH"}
	writes := 0
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		raw, _ := json.Marshal(map[string]any{"policy": map[string]any{}, "tags": map[string]any{"7": map[string]any{"name": "Synthetic group", "policy": policy}}})
		return raw, nil
	})
	svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if target != "tag:7" || mtype != fwapp.MTypeSet || data["item"] != "policy" {
			t.Fatal("wrong scope")
		}
		value := data["value"].(map[string]any)
		if len(value) != 1 || value["safeSearch"] == nil {
			t.Fatal("not a narrow service update")
		}
		config := value["safeSearch"].(map[string]any)
		if config["future"] != "SECRET" || config["state"] != nil {
			t.Fatal("state/preservation mismatch")
		}
		policy["safeSearch"] = config
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	path := "/v1/fw-app/protection/scopes"
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path+"?service=safe_search", nil))
	var view fwapp.ProtectionScopesView
	if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(rr.Body.Bytes(), &view) != nil || strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatalf("unsafe read %d %s", rr.Code, rr.Body.String())
	}
	var revision string
	for _, scope := range view.Scopes {
		if scope.Kind == "tag" && scope.ID == "7" {
			revision = scope.Revision
			if scope.State != "inherit" {
				t.Fatal("false was not inheritance")
			}
		}
	}
	if revision == "" {
		t.Fatal("tag scope missing")
	}
	body := `{"service":"safe_search","kind":"tag","id":"7","revision":"` + revision + `","state":"exclude"}`
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 200 || writes != 1 || policy["ssh"] != "SECRET_SSH" {
		t.Fatalf("write %d %s", rr.Code, rr.Body.String())
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
	if !strings.Contains(rr.Body.String(), "protection.scope") || !strings.Contains(rr.Body.String(), "exclude") || strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatal("unsafe/missing history")
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
	if rr.Code != 409 || writes != 1 {
		t.Fatal("stale request wrote")
	}
	for _, bad := range []string{body + ` {}`, strings.TrimSuffix(body, "}") + `,"rawPolicy":{}}`, strings.Replace(body, `"id":"7"`, `"id":"arbitrary"`, 1)} {
		rr = httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(bad)))
		if rr.Code != 400 && rr.Code != 409 || writes != 1 {
			t.Fatal("unsupported request wrote")
		}
	}
	rr = httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path+"?service=family", nil))
	if rr.Code != 400 {
		t.Fatal("unsupported service read accepted")
	}
}

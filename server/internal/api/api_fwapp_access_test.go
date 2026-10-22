package api_test

import (
	"context"
	"encoding/json"
	"fireproxy/server/internal/fwapp"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAccessReadAllowlist(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		return json.RawMessage(`{"eMembers":[{"eid":"synthetic-client","dName":"Synthetic phone","privateKey":"SECRET"}]}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/fw-app/access", nil))
	if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status %d", rr.Code)
	}
	if strings.Contains(rr.Body.String(), "SECRET") {
		t.Fatal("unallowlisted field exposed")
	}
	var view fwapp.AccessView
	if err := json.Unmarshal(rr.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.Inventory == nil || len(view.Inventory.Clients) != 1 || view.Inventory.Clients[0].Name != "Synthetic phone" {
		t.Fatal("missing inventory")
	}
}

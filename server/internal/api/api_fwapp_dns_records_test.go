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

func TestDNSRecordsEndpointNarrowWriteAndHistory(t *testing.T) {
	for _, action := range []string{"address", "resolve"} {
		t.Run(action, func(t *testing.T) {
			svc := fwAppTestPair(t, nil)
			row := map[string]any{"pid": "42", "action": action, "type": "dns", "target": "synthetic.test", "resolver": "192.0.2.1", "scope": []string{"AA:BB:CC:DD:EE:01"}, "opaque": "SECRET"}
			writes := 0
			svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
				raw, _ := json.Marshal(map[string]any{"policyRules": []any{row}})
				return raw, nil
			})
			svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
				if mtype != fwapp.MTypeCmd || data["item"] != "policy:update" || target != "0.0.0.0" {
					t.Fatal("unexpected operation")
				}
				value := data["value"].(map[string]any)
				if len(value) != 2 || value["pid"] != "42" || value["resolver"] != "2001:db8::1" {
					t.Fatal("unreviewed fields in patch")
				}
				row["resolver"] = value["resolver"]
				row["hitCount"] = 12
				writes++
				return json.RawMessage(`{"code":200}`), nil
			})
			_, mux, _ := fwAppHistServer(t, svc, nil)
			path := "/v1/fw-app/services/dns/records"
			rr := httptest.NewRecorder()
			mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
			var view fwapp.DNSRecordsView
			if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(rr.Body.Bytes(), &view) != nil || len(view.Records) != 1 || !view.Records[0].Writable || strings.Contains(rr.Body.String(), "SECRET") {
				t.Fatalf("unsafe GET: %d %s", rr.Code, rr.Body.String())
			}
			body := `{"id":"42","revision":"` + view.Records[0].Revision + `","answer":"2001:db8::1"}`
			rr = httptest.NewRecorder()
			mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
			if rr.Code != 200 || writes != 1 || row["scope"] == nil || row["opaque"] != "SECRET" {
				t.Fatalf("update: %d %s", rr.Code, rr.Body.String())
			}
			rr = httptest.NewRecorder()
			mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
			if !strings.Contains(rr.Body.String(), "service.dns_records") || strings.Contains(rr.Body.String(), "SECRET") || strings.Contains(rr.Body.String(), "AA:BB") {
				t.Fatal("unsafe or missing history")
			}
			rr = httptest.NewRecorder()
			mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(body)))
			if rr.Code != 409 || writes != 1 {
				t.Fatal("stale draft wrote")
			}
			for _, bad := range []string{body + `{}`, `{"id":"42","revision":"` + view.Records[0].Revision + `","scope":[]}`} {
				rr = httptest.NewRecorder()
				mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPatch, path, strings.NewReader(bad)))
				if rr.Code != 400 || writes != 1 {
					t.Fatal("unknown or trailing JSON accepted")
				}
			}
		})
	}
}

func TestDNSResolverUnsupportedValueIsWithheld(t *testing.T) {
	svc := fwAppTestPair(t, nil)
	svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
		return json.RawMessage(`{"policyRules":[{"pid":"42","action":"resolve","type":"dns","target":"synthetic.test","resolver":"https://name:PRIVATE_TOKEN@dns.example.test/query"}]}`), nil
	})
	_, mux, _ := fwAppHistServer(t, svc, nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/fw-app/services/dns/records", nil))
	var view fwapp.DNSRecordsView
	if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &view) != nil || len(view.Records) != 1 || view.Records[0].Writable || !view.Records[0].AnswerWithheld || view.Records[0].Answer != "" || strings.Contains(rr.Body.String(), "PRIVATE_TOKEN") {
		t.Fatal("unsupported resolver leaked or became writable", rr.Code, rr.Body.String())
	}
}

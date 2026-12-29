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

func TestDNSDeleteAPIReviewHistoryAndStrictFields(t *testing.T) {
	for _, action := range []string{"address", "resolve"} {
		t.Run(action, func(t *testing.T) {
			svc := fwAppTestPair(t, nil)
			deleted := false
			writes := 0
			row := map[string]any{"pid": "42", "type": "dns", "action": action, "target": "synthetic.invalid", "resolver": "192.0.2.10", "private": "SECRET"}
			svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
				rows := []any{}
				if !deleted {
					rows = append(rows, row)
				}
				raw, _ := json.Marshal(map[string]any{"policyRules": rows})
				return raw, nil
			})
			svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
				if target != "0.0.0.0" {
					t.Fatal("wrong target")
				}
				if mtype == fwapp.MTypeGet {
					if data["item"] != "policy" || data["value"].(map[string]any)["pid"] != "42" {
						t.Fatal("wrong getter")
					}
					if deleted {
						return json.RawMessage(`{"code":404}`), nil
					}
					raw, _ := json.Marshal(map[string]any{"code": 200, "data": row})
					return raw, nil
				}
				if data["item"] != "policy:delete" || len(data["value"].(map[string]any)) != 1 || data["value"].(map[string]any)["policyID"] != "42" {
					t.Fatal("wrong delete payload")
				}
				writes++
				deleted = true
				return json.RawMessage(`{"code":200,"data":{"pid":"42","deleted":true}}`), nil
			})
			_, mux, _ := fwAppHistServer(t, svc, nil)
			rr := httptest.NewRecorder()
			mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/fw-app/services/dns/records", nil))
			var view fwapp.DNSRecordsView
			if rr.Code != 200 || json.Unmarshal(rr.Body.Bytes(), &view) != nil {
				t.Fatal("read failed")
			}
			body := `{"revision":"` + view.Records[0].Revision + `"}`
			path := "/v1/fw-app/services/dns/records/42"
			for _, bad := range []string{body + `{}`, strings.TrimSuffix(body, "}") + `,"force":true}`, `{"revision":"bad"}`} {
				rr = httptest.NewRecorder()
				mux.ServeHTTP(rr, httptest.NewRequest(http.MethodDelete, path, strings.NewReader(bad)))
				if rr.Code != 400 || writes != 0 {
					t.Fatal("invalid deletion accepted", rr.Code)
				}
			}
			rr = httptest.NewRecorder()
			mux.ServeHTTP(rr, httptest.NewRequest(http.MethodDelete, path, strings.NewReader(body)))
			if rr.Code != 200 || writes != 1 || rr.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rr.Body.String(), `"deleted":true`) {
				t.Fatal("deletion failed", rr.Code, rr.Body.String())
			}
			rr = httptest.NewRecorder()
			mux.ServeHTTP(rr, httptest.NewRequest(http.MethodDelete, path, strings.NewReader(body)))
			if rr.Code != 409 || writes != 1 {
				t.Fatal("removed record retried")
			}
			rr = httptest.NewRecorder()
			mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
			if !strings.Contains(rr.Body.String(), "service.dns_record_delete") || strings.Contains(rr.Body.String(), "SECRET") {
				t.Fatal("unsafe removal history")
			}
		})
	}
}

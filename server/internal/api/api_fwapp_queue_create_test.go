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

func TestQueueCreationAPIExactPayloadStrictReviewAndHistory(t *testing.T) {
	for _, match := range []string{"ip", "country"} {
		t.Run(match, func(t *testing.T) {
			svc := fwAppTestPair(t, nil)
			rows := []any{}
			writes := 0
			svc.SetFetchInit(func(context.Context, fwapp.Creds) (json.RawMessage, error) {
				raw, _ := json.Marshal(map[string]any{"policyRules": rows, "policy": map[string]any{"private": "SECRET"}, "networkProfiles": map[string]any{"lan-one": map[string]any{"name": "Synthetic LAN", "policy": map[string]any{}}}})
				return raw, nil
			})
			svc.SetSendFn(func(_ context.Context, _ fwapp.Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
				if mtype == fwapp.MTypeGet && data["item"] == "country:supported" {
					return json.RawMessage(`{"code":200,"data":{"supported":["CA","US"]}}`), nil
				}
				if mtype == fwapp.MTypeGet && data["item"] == "policies" {
					raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"policies": rows, "number": len(rows)}})
					return raw, nil
				}
				if mtype != fwapp.MTypeCmd || data["item"] != "policy:create" || target != "0.0.0.0" {
					t.Fatal("wrong creation command")
				}
				value := data["value"].(map[string]any)
				if len(value) != 9 || value["tag"].([]string)[0] != "intf:lan-one" || value["trafficDirection"] != "download" || value["rateLimit"] != float64(25) {
					t.Fatal("not reviewed payload", value)
				}
				row := map[string]any{"pid": "100"}
				for k, v := range value {
					row[k] = v
				}
				rows = append(rows, row)
				writes++
				raw, _ := json.Marshal(map[string]any{"code": 200, "data": row})
				return raw, nil
			})
			_, mux, _ := fwAppHistServer(t, svc, nil)
			path := "/v1/fw-app/queue/create"
			rr := httptest.NewRecorder()
			getPath := path
			if match == "country" {
				getPath += "?match=country"
			}
			mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, getPath, nil))
			var view fwapp.QueueCreationView
			if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(rr.Body.Bytes(), &view) != nil || !view.Writable || strings.Contains(rr.Body.String(), "SECRET") {
				t.Fatal("unsafe read", rr.Code, rr.Body.String())
			}
			body := `{"revision":"` + view.Revision + `","type":"ip","target":"192.0.2.0/24","kind":"network","id":"lan-one","traffic_direction":"download","priority":4,"rate_limit_mbps":25,"discipline":"cake"}`
			if match == "country" {
				body = strings.Replace(body, `"type":"ip","target":"192.0.2.0/24"`, `"type":"country","target":"US"`, 1)
				if !view.CountryVocabulary || view.MatchType != "country" {
					t.Fatal("country query not dispatched")
				}
			}
			for _, bad := range []string{body + `{}`, strings.TrimSuffix(body, "}") + `,"disabled":false}`, strings.Replace(body, `"priority":4`, `"priority":3`, 1)} {
				rr = httptest.NewRecorder()
				mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, strings.NewReader(bad)))
				if rr.Code != 400 || writes != 0 {
					t.Fatal("invalid write passed", rr.Code)
				}
			}
			rr = httptest.NewRecorder()
			mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
			if rr.Code != 200 || writes != 1 || rr.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("create failed", rr.Code, rr.Body.String())
			}
			rr = httptest.NewRecorder()
			mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
			if rr.Code != 409 || writes != 1 {
				t.Fatal("stale create repeated")
			}
			rr = httptest.NewRecorder()
			mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/history", nil))
			if !strings.Contains(rr.Body.String(), "queue.rule_create") || strings.Contains(rr.Body.String(), "SECRET") {
				t.Fatal("creation history missing or unsafe")
			}
		})
	}
}

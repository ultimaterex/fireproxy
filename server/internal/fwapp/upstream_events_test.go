package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestUpstreamEventAllowlistAndIdentity(t *testing.T) {
	raw := json.RawMessage(`{"ts":1700000000000,"event_type":"state","state_type":"wan_conn","state_key":"eth0","state_value":0,"prev_state_value":1,"labels":{"secret":"SECRET"}}`)
	event, ok := parseUpstreamEvent("system", raw)
	if !ok || event.Timestamp != 1700000000 || event.Value == nil || *event.Value != 0 || event.Previous == nil || *event.Previous != 1 {
		t.Fatalf("event %+v", event)
	}
	same, _ := parseUpstreamEvent("system", raw)
	distinct, _ := parseUpstreamEvent("system", json.RawMessage(strings.Replace(string(raw), `"eth0"`, `"eth1"`, 1)))
	if same.ID != event.ID || event.ID == distinct.ID {
		t.Fatal("equal timestamps lost event identity")
	}
	encoded, _ := json.Marshal(event)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "labels") {
		t.Fatal("raw payload leaked")
	}
	activity, ok := parseUpstreamEvent("activity", json.RawMessage(`{"ts":1700000000.125,"id":"source-id","target":"synthetic-object","success":false,"action":{"item":"policy","value":{"password":"SECRET"}},"origin":{"secret":"SECRET"},"diff":{"password":"SECRET"},"appInfo":{"deviceName":"Synthetic phone","token":"SECRET"}}`))
	if !ok || activity.Timestamp != 1700000000.125 || activity.Actor != "Synthetic phone" || activity.Success == nil || *activity.Success {
		t.Fatalf("activity %+v", activity)
	}
	encoded, _ = json.Marshal(activity)
	if strings.Contains(string(encoded), "SECRET") {
		t.Fatal("configuration leaked")
	}
	unknown, ok := parseUpstreamEvent("system", json.RawMessage(`{"ts":1700000000000,"event_type":"new_event"}`))
	if !ok || unknown.Kind != "new_event" || unknown.Value != nil || unknown.Success != nil {
		t.Fatal("unknown state guessed")
	}
	for _, raw := range []string{`null`, `{}`, `{"ts":null}`, `{"ts":"bad"}`, `{"ts":-1}`} {
		if _, ok := parseUpstreamEvent("activity", json.RawMessage(raw)); ok {
			t.Fatalf("invalid event accepted %s", raw)
		}
	}
}

func TestUpstreamEventReadBoundsAndSourceQueries(t *testing.T) {
	svc, _ := pairedMutateService(t)
	const begin, end int64 = 1699999999000, 1700000001000
	for _, source := range []string{"system", "activity"} {
		svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
			if mtype != MTypeGet || target != "0.0.0.0" {
				t.Fatal("non-read request")
			}
			value := data["value"].(map[string]any)
			if source == "system" {
				if data["item"] != "events" || value["min"] != begin || value["max"] != end || value["limit_count"] != 500 {
					t.Fatal("system query bounds")
				}
				return json.RawMessage(`{"code":200,"data":[{"ts":1700000000000,"event_type":"state"},{"ts":1700000000000,"event_type":"state"},{"ts":1}]}`), nil
			}
			if data["item"] != "actionHistory" || value["ts"] != float64(begin)/1000 || value["ets"] != float64(end)/1000 || value["count"] != 500 {
				t.Fatal("activity query bounds")
			}
			return json.RawMessage(`{"code":200,"data":{"actions":[{"ts":1700000000,"action":{"item":"policy"}}],"count":1,"nextTs":1700000000}}`), nil
		})
		view, err := svc.GetUpstreamEvents(context.Background(), source, begin, end)
		if err != nil || len(view.Events) != 1 || view.Coverage != "bounded" {
			t.Fatalf("view %+v err %v", view, err)
		}
		if source == "system" && view.Omitted != 2 {
			t.Fatalf("omitted %d", view.Omitted)
		}
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("invalid request reached router")
		return nil, nil
	})
	if _, err := svc.GetUpstreamEvents(context.Background(), "command", begin, end); err == nil {
		t.Fatal("unknown source accepted")
	}
	if _, err := svc.GetUpstreamEvents(context.Background(), "system", 1, 32*86400000); err == nil {
		t.Fatal("unbounded window")
	}
}

func TestUpstreamEventUnavailableAndPairingBoundary(t *testing.T) {
	svc, _ := pairedMutateService(t)
	for _, raw := range []string{`{"code":500,"data":[]}`, `{"code":200,"data":null}`, `{"code":200,"data":{}}`} {
		svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
			return json.RawMessage(raw), nil
		})
		if _, err := svc.GetUpstreamEvents(context.Background(), "system", 1699999999000, 1700000001000); err == nil {
			t.Fatalf("failed read treated as empty: %s", raw)
		}
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		if err := svc.Unpair(); err != nil {
			t.Fatal(err)
		}
		return json.RawMessage(`{"code":200,"data":[]}`), nil
	})
	if _, err := svc.GetUpstreamEvents(context.Background(), "system", 1699999999000, 1700000001000); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("pairing change not rejected: %v", err)
	}
}

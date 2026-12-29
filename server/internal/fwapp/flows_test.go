package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestFlowRecordIdentityDirectionsAndCoverage(t *testing.T) {
	raw := `{"ts":1700000000.125,"ltype":"flow","device":"02:00:00:00:00:01","deviceIP":"192.0.2.1","ip":"203.0.113.1","host":"synthetic.example","fd":"in","protocol":"tcp","devicePort":12345,"port":443,"upload":0,"download":"25","count":2,"duration":1.5,"privateKey":"SECRET","appHosts":["SECRET"]}`
	row, ok := parseFlowRecord(json.RawMessage(raw), "network")
	if !ok || row.Timestamp != 1700000000.125 || row.Outcome != "observed" || row.Upload == nil || *row.Upload != 0 || row.Download == nil || *row.Download != 25 || row.PeerPort == nil || *row.PeerPort != 443 || row.Direction != "in" {
		t.Fatalf("row %+v", row)
	}
	same, _ := parseFlowRecord(json.RawMessage(raw), "network")
	distinct, _ := parseFlowRecord(json.RawMessage(strings.Replace(raw, "203.0.113.1", "203.0.113.2", 1)), "network")
	if row.ID != same.ID || row.ID == distinct.ID {
		t.Fatal("observation fingerprint lost exact replay or equal-time endpoint")
	}
	other, _ := parseFlowRecord(json.RawMessage(strings.Replace(raw, `"SECRET"]`, `"DIFFERENT"]`, 1)), "network")
	if row.ID == other.ID {
		t.Fatal("distinct raw observation collapsed after allowlisting")
	}
	encoded, _ := json.Marshal(row)
	if strings.Contains(string(encoded), "SECRET") {
		t.Fatal("unallowlisted payload leaked")
	}
	blocked, ok := parseFlowRecord(json.RawMessage(`{"ts":1700000000,"ltype":"audit","device":"02:00:00:00:00:01","type":"dns","domain":"synthetic.example","pid":7,"reason":"policy","port":53}`), "network")
	if !ok || blocked.Outcome != "blocked" || blocked.Upload != nil || blocked.Download != nil || blocked.Rule != "7" {
		t.Fatalf("audit %+v", blocked)
	}
	unknown, _ := parseFlowRecord(json.RawMessage(`{"ts":1700000000,"upload":"","download":null,"port":0,"devicePort":65536}`), "local")
	if unknown.Outcome != "unknown" || unknown.Upload != nil || unknown.Download != nil || unknown.PeerPort != nil || unknown.DevicePort != nil {
		t.Fatal("unknown counters/ports fabricated")
	}
	for _, raw := range []string{`null`, `{}`, `{"ts":null}`, `{"ts":-1}`, `{"ts":"bad"}`} {
		if _, ok := parseFlowRecord(json.RawMessage(raw), "network"); ok {
			t.Fatalf("bad record accepted %s", raw)
		}
	}
}

func TestFlowReadFiltersAndFixedBounds(t *testing.T) {
	svc, _ := pairedMutateService(t)
	for _, scope := range []string{"network", "local"} {
		for _, outcome := range []string{"all", "observed", "blocked"} {
			query := FlowQuery{Scope: scope, Outcome: outcome, Device: "02:00:00:00:00:01", Begin: 1699999999000, End: 1700000001000}
			svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
				if mtype != MTypeGet || target != "0.0.0.0" || data["item"] != "flows" || data["apiVer"] != 3 || data["count"] != 500 || data["begin"] != 1699999999.0 || data["end"] != 1700000001.0 || data["mac"] != query.Device {
					t.Fatalf("query %+v", data)
				}
				if _, ok := data["value"]; ok {
					t.Fatal("flow options must be at data root")
				}
				if data["regular"] != (scope == "network" && outcome != "blocked") || data["local"] != (scope == "local" && outcome != "blocked") || data["audit"] != (scope == "network" && outcome != "observed") || data["localAudit"] != (scope == "local" && outcome != "observed") {
					t.Fatalf("feed scope %+v", data)
				}
				return json.RawMessage(`{"code":200,"data":{"flows":[{"ts":1700000000,"ltype":"flow","device":"02:00:00:00:00:01","upload":0,"download":10},{"ts":1700000000,"ltype":"audit","device":"02:00:00:00:00:01"},{"ts":1700000000,"ltype":"audit","device":"02:00:00:00:00:02"},{"ts":1}],"nextTs":1700000000}}`), nil
			})
			view, err := svc.GetFlows(context.Background(), query)
			want := 1
			if outcome == "all" {
				want = 2
			}
			if err != nil || len(view.Records) != want || view.Coverage != "returned-records" {
				t.Fatalf("view %+v err %v", view, err)
			}
		}
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("invalid filter reached router")
		return nil, nil
	})
	for _, q := range []FlowQuery{{Scope: "cmd", Outcome: "all", Begin: 1, End: 1000}, {Scope: "network", Outcome: "all", Device: "not-a-mac", Begin: 1, End: 1000}, {Scope: "network", Outcome: "all", Begin: 1, End: 32 * 86400000}} {
		if _, err := svc.GetFlows(context.Background(), q); err == nil {
			t.Fatal("invalid query accepted")
		}
	}
}

func TestFlowFailuresAndPairingBoundary(t *testing.T) {
	svc, _ := pairedMutateService(t)
	q := FlowQuery{Scope: "network", Outcome: "all", Begin: 1699999999000, End: 1700000001000}
	for _, raw := range []string{`{"code":500,"data":{"flows":[]}}`, `{"code":200,"data":{"flows":null}}`, `{"code":200,"data":{}}`} {
		svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
			return json.RawMessage(raw), nil
		})
		if _, err := svc.GetFlows(context.Background(), q); err == nil {
			t.Fatal("unavailable flow response treated as empty")
		}
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		if err := svc.Unpair(); err != nil {
			t.Fatal(err)
		}
		return json.RawMessage(`{"code":200,"data":{"flows":[]}}`), nil
	})
	if _, err := svc.GetFlows(context.Background(), q); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("pair boundary: %v", err)
	}
}

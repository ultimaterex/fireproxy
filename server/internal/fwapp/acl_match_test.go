package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func validACLMatch() ACLMatchRequest {
	return ACLMatchRequest{LocalMAC: "02:00:00:00:00:01", LocalPort: 12345, RemoteType: "ip", RemoteValue: "192.0.2.1", RemotePort: 443, Protocol: "tcp", Direction: "outbound"}
}

func TestACLMatchExactPassiveCommandAndAllowlist(t *testing.T) {
	svc, _ := pairedMutateService(t)
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if mtype != MTypeCmd || target != "0.0.0.0" || len(data) != 2 || data["item"] != "acl:check" {
			t.Fatalf("wrong read contract %s %+v %s", mtype, data, target)
		}
		value := data["value"].(map[string]any)
		if len(value) != 7 || value["localMac"] != "02:00:00:00:00:01" || value["localPort"] != 12345 || value["remoteType"] != "ip" || value["remoteVal"] != "192.0.2.1" || value["remotePort"] != 443 || value["protocol"] != "tcp" || value["direction"] != "outbound" {
			t.Fatalf("tuple changed %+v", value)
		}
		return json.RawMessage(`{"code":200,"data":{"matchedRule":{"pid":"42","type":"category","action":"block","target":"SECRET","scope":["SECRET"],"appTimeUsage":{"token":"SECRET"}},"raw":"SECRET"}}`), nil
	})
	view, err := svc.GetACLMatch(context.Background(), validACLMatch())
	if err != nil || calls != 1 || view.MatchedRule == nil || view.MatchedRule.ID != "42" || view.MatchedRule.Action != "block" || view.Coverage != "bounded" || view.ReadAt == "" || len(view.Limitations) != 3 {
		t.Fatalf("view %+v %v", view, err)
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "scope") {
		t.Fatal("raw rule context escaped")
	}
}

func TestACLMatchNullUnknownAndMalformedResponses(t *testing.T) {
	svc, _ := pairedMutateService(t)
	for _, raw := range []string{`{"code":200,"data":{}}`, `{"code":200,"data":{"matchedRule":false}}`, `{"code":200,"data":{"matchedRule":{"pid":null,"type":"ip"}}}`, `{"code":200,"data":{"matchedRule":{"pid":"42","type":"ip","action":"route"}}}`, `{"code":500,"data":{"matchedRule":null}}`} {
		svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
			return json.RawMessage(raw), nil
		})
		if _, err := svc.GetACLMatch(context.Background(), validACLMatch()); err == nil {
			t.Fatalf("malformed result accepted %s", raw)
		}
	}
	for _, raw := range []string{`{"code":200,"data":{"matchedRule":null}}`, `{"code":200,"data":{"matchedRule":{"pid":42,"type":"ip"}}}`} {
		svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
			return json.RawMessage(raw), nil
		})
		view, err := svc.GetACLMatch(context.Background(), validACLMatch())
		if err != nil || view.Coverage != "bounded" || len(view.Limitations) == 0 {
			t.Fatalf("bounded observation %+v %v", view, err)
		}
		if view.MatchedRule != nil && view.MatchedRule.Action != "" {
			t.Fatal("missing action inferred")
		}
	}
}

func TestACLMatchValidationAndPairingBoundary(t *testing.T) {
	svc, _ := pairedMutateService(t)
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("invalid tuple reached transport")
		return nil, nil
	})
	for _, change := range []func(*ACLMatchRequest){
		func(q *ACLMatchRequest) { q.LocalMAC = "invalid" }, func(q *ACLMatchRequest) { q.LocalPort = 0 }, func(q *ACLMatchRequest) { q.RemotePort = 65536 }, func(q *ACLMatchRequest) { q.Protocol = "icmp" }, func(q *ACLMatchRequest) { q.Direction = "bidirection" }, func(q *ACLMatchRequest) { q.RemoteValue = "192.0.2.1; reboot" }, func(q *ACLMatchRequest) { q.RemoteType = "url" }, func(q *ACLMatchRequest) { q.RemoteType = "domain"; q.RemoteValue = "*.example.test" }, func(q *ACLMatchRequest) { q.RemoteType = "domain"; q.RemoteValue = "-bad.test" },
	} {
		q := validACLMatch()
		change(&q)
		if _, err := svc.GetACLMatch(context.Background(), q); !errors.Is(err, ErrACLMatchInvalid) {
			t.Fatalf("bad query %+v %v", q, err)
		}
	}
	svc.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
		value := data["value"].(map[string]any)
		if value["remoteVal"] != "example.test" || value["protocol"] != "udp" || value["direction"] != "inbound" {
			t.Fatal("domain tuple not normalized")
		}
		if err := svc.Unpair(); err != nil {
			t.Fatal(err)
		}
		return json.RawMessage(`{"code":200,"data":{"matchedRule":null}}`), nil
	})
	q := validACLMatch()
	q.RemoteType = "domain"
	q.RemoteValue = "EXAMPLE.TEST"
	q.Protocol = "udp"
	q.Direction = "inbound"
	if _, err := svc.GetACLMatch(context.Background(), q); !errors.Is(err, ErrNotPaired) {
		t.Fatalf("pair boundary %v", err)
	}
}

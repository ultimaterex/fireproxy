package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func dnsCreationFixture(t *testing.T) (*Service, map[string]any, *int) {
	t.Helper()
	svc, root, _ := regionsTestService(t)
	writes := new(int)
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype == MTypeGet && data["item"] == "policies" {
			return completeRuleFixture(t, root["policyRules"]), nil
		}
		if mtype != MTypeCmd || data["item"] != "policy:create" || target != "0.0.0.0" {
			t.Fatal("unexpected DNS operation")
		}
		value := data["value"].(map[string]any)
		if (value["action"] != "address" && value["action"] != "resolve") || value["type"] != "dns" || value["direction"] != "outbound" {
			t.Fatal("wrong DNS behavior")
		}
		if value["action"] == "address" && value["ipOnly"] != true {
			t.Fatal("missing address ipOnly")
		}
		if value["action"] == "resolve" {
			if _, exists := value["ipOnly"]; exists {
				t.Fatal("address flag on resolver")
			}
		}
		for key := range value {
			switch key {
			case "action", "type", "target", "resolver", "direction", "ipOnly", "notes", "scope", "tag":
			default:
				t.Fatal("unreviewed field", key)
			}
		}
		row := map[string]any{"pid": "100"}
		for k, v := range value {
			row[k] = v
		}
		root["policyRules"] = append(root["policyRules"].([]any), row)
		*writes++
		return queueRuleFixture(row), nil
	})
	return svc, root, writes
}
func dnsCreationRequest(view DNSCreationView) DNSCreateRequest {
	return DNSCreateRequest{Revision: view.Revision, Domain: "synthetic.invalid", Answer: "2001:db8::10", Notes: "Synthetic note", Kind: "network", ID: "lan-one"}
}
func TestDNSCreationNarrowPayloadExactScopesReadback(t *testing.T) {
	for _, scope := range []struct{ kind, id string }{{"system", "0.0.0.0"}, {"device", "02:00:00:00:00:01"}, {"network", "lan-one"}, {"tag", "7"}, {"tag", "8"}} {
		t.Run(scope.kind+scope.id, func(t *testing.T) {
			svc, root, writes := dnsCreationFixture(t)
			view, err := svc.GetDNSCreation(context.Background())
			if err != nil || !view.Writable {
				t.Fatal(err)
			}
			req := dnsCreationRequest(view)
			req.Kind, req.ID = scope.kind, scope.id
			result, err := svc.CreateDNSRecord(context.Background(), req)
			if err != nil || result.Record == nil || !result.Attempted || *writes != 1 || result.Record.Answer != req.Answer || result.Record.ExactMatch != nil {
				t.Fatalf("create %+v %v", result, err)
			}
			row := root["policyRules"].([]any)[0].(map[string]any)
			if _, exists := row["domainExactMatch"]; exists {
				t.Fatal("unsupported matching flag submitted")
			}
			if scope.kind == "network" && row["tag"].([]string)[0] != "intf:lan-one" {
				t.Fatal("wrong network selector")
			}
			if scope.id == "8" && row["tag"].([]string)[0] != "userTag:8" {
				t.Fatal("wrong tag type")
			}
			encoded, _ := json.Marshal(result)
			if strings.Contains(string(encoded), "SECRET") {
				t.Fatal("source private fields leaked")
			}
			if root["policy"].(map[string]any)["private"] != "SECRET" {
				t.Fatal("unrelated policy changed")
			}
		})
	}
}
func TestDNSCreationDuplicatePausedResolverUnknown(t *testing.T) {
	for _, action := range []string{"address", "resolve"} {
		for _, selector := range []map[string]any{{"tag": []string{"intf:lan-one"}}, {"guids": []string{"unknown"}}} {
			svc, root, writes := dnsCreationFixture(t)
			row := map[string]any{"pid": "42", "type": "domain", "action": action, "target": "*.synthetic.invalid", "resolver": "192.0.2.1", "disabled": "1", "method": "auto", "domainExactMatch": true}
			for k, v := range selector {
				row[k] = v
			}
			root["policyRules"] = []any{row}
			view, err := svc.GetDNSCreation(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			result, err := svc.CreateDNSRecord(context.Background(), dnsCreationRequest(view))
			if !errors.Is(err, ErrDNSCreateExists) || result.Attempted || *writes != 0 || row["disabled"] != "1" {
				t.Fatal("unsafe duplicate creation", err)
			}
		}
	}
}
func TestDNSCreationInvalidConflictAndCapacity(t *testing.T) {
	svc, root, writes := dnsCreationFixture(t)
	view, _ := svc.GetDNSCreation(context.Background())
	for _, change := range []func(*DNSCreateRequest){func(r *DNSCreateRequest) { r.Domain = "*.synthetic.invalid" }, func(r *DNSCreateRequest) { r.Domain = "SYNTHETIC.invalid" }, func(r *DNSCreateRequest) { r.Answer = "192.0.2.0/24" }, func(r *DNSCreateRequest) { r.Answer = "resolver.invalid" }, func(r *DNSCreateRequest) { r.Notes = strings.Repeat("é", 101) }, func(r *DNSCreateRequest) { r.Notes = "bad\rnote" }, func(r *DNSCreateRequest) { r.ID = "missing" }} {
		req := dnsCreationRequest(view)
		change(&req)
		if _, err := svc.CreateDNSRecord(context.Background(), req); !errors.Is(err, ErrDNSCreateInvalid) {
			t.Fatal("invalid accepted", err)
		}
	}
	rows := []any{}
	for i := 0; i < 256; i++ {
		rows = append(rows, map[string]any{"pid": fmt.Sprint(i + 1), "type": "dns", "action": "address", "target": "other.invalid", "resolver": "192.0.2.1"})
	}
	root["policyRules"] = rows
	atLimit, err := svc.GetDNSCreation(context.Background())
	if err != nil || atLimit.Writable || len(atLimit.Rules) != 256 {
		t.Fatal("no capacity left for readback")
	}
	if _, err := svc.CreateDNSRecord(context.Background(), dnsCreationRequest(atLimit)); !errors.Is(err, ErrDNSCreateConflict) || *writes != 0 {
		t.Fatal("full inventory wrote")
	}
	if _, err := svc.CreateDNSRecord(context.Background(), dnsCreationRequest(view)); !errors.Is(err, ErrDNSCreateConflict) {
		t.Fatal("stale snapshot accepted")
	}
}
func TestDNSCreationUncertainRequiresCompleteStoredReadback(t *testing.T) {
	for _, mode := range []string{"transport", "ack-only", "not-stored", "wrong-answer", "wrong-ip-only", "matching-flag", "existing-id"} {
		t.Run(mode, func(t *testing.T) {
			svc, root, _ := dnsCreationFixture(t)
			if mode == "existing-id" {
				root["policyRules"] = []any{map[string]any{"pid": "100", "type": "dns", "action": "block", "target": "other.invalid"}}
			}
			calls := 0
			svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
				if mtype == MTypeGet && data["item"] == "policies" {
					return completeRuleFixture(t, root["policyRules"]), nil
				}
				calls++
				if mode == "transport" {
					return nil, errors.New("PRIVATE")
				}
				if mode == "ack-only" {
					return json.RawMessage(`{"code":200}`), nil
				}
				row := map[string]any{"pid": "100"}
				for k, v := range data["value"].(map[string]any) {
					row[k] = v
				}
				if mode == "wrong-answer" {
					row["resolver"] = "192.0.2.22"
				}
				if mode == "wrong-ip-only" {
					row["ipOnly"] = false
				}
				if mode == "matching-flag" {
					row["domainExactMatch"] = "false"
				}
				if mode != "not-stored" {
					root["policyRules"] = append(root["policyRules"].([]any), row)
				}
				return queueRuleFixture(row), nil
			})
			view, _ := svc.GetDNSCreation(context.Background())
			result, err := svc.CreateDNSRecord(context.Background(), dnsCreationRequest(view))
			if !errors.Is(err, ErrDNSCreateUncertain) || !result.Attempted || calls != 1 {
				t.Fatal("uncertain confirmed or retried", err)
			}
		})
	}
}

func TestDNSResolverCreationNarrowScopesAndPausedDuplicates(t *testing.T) {
	for _, scope := range []struct{ kind, id string }{{"system", "0.0.0.0"}, {"network", "lan-one"}, {"device", "02:00:00:00:00:01"}, {"tag", "7"}, {"tag", "8"}} {
		svc, root, writes := dnsCreationFixture(t)
		view, err := svc.GetDNSCreation(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		req := dnsCreationRequest(view)
		req.Action = "resolve"
		req.Kind, req.ID = scope.kind, scope.id
		result, err := svc.CreateDNSRecord(context.Background(), req)
		if err != nil || result.Record == nil || result.Record.Action != "resolve" || *writes != 1 {
			t.Fatalf("resolver %+v %v", result, err)
		}
		row := root["policyRules"].([]any)[0].(map[string]any)
		if _, exists := row["ipOnly"]; exists {
			t.Fatal("address behavior requested")
		}
		if _, exists := row["domainExactMatch"]; exists {
			t.Fatal("unsupported matching flag")
		}
		row["disabled"] = "1"
		fresh, _ := svc.GetDNSCreation(context.Background())
		req.Revision = fresh.Revision
		_, err = svc.CreateDNSRecord(context.Background(), req)
		if !errors.Is(err, ErrDNSCreateExists) || *writes != 1 || row["disabled"] != "1" {
			t.Fatal("paused duplicate resumed")
		}
	}
}
func TestDNSResolverCreationRejectsUnexpectedStoredFlagsAndActions(t *testing.T) {
	for _, flag := range []string{"ipOnly", "domainExactMatch", "action"} {
		svc, root, writes := dnsCreationFixture(t)
		view, _ := svc.GetDNSCreation(context.Background())
		req := dnsCreationRequest(view)
		req.Action = "resolve"
		svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
			if mtype == MTypeGet {
				return completeRuleFixture(t, root["policyRules"]), nil
			}
			*writes++
			row := map[string]any{"pid": "100"}
			for k, v := range data["value"].(map[string]any) {
				row[k] = v
			}
			row[flag] = true
			if flag == "action" {
				row[flag] = "address"
			}
			root["policyRules"] = []any{row}
			return queueRuleFixture(row), nil
		})
		result, err := svc.CreateDNSRecord(context.Background(), req)
		if !errors.Is(err, ErrDNSCreateUncertain) || !result.Attempted || *writes != 1 || result.Record != nil {
			t.Fatalf("unexpected %s confirmed %+v %v", flag, result, err)
		}
	}
	svc, _, writes := dnsCreationFixture(t)
	view, _ := svc.GetDNSCreation(context.Background())
	req := dnsCreationRequest(view)
	req.Action = "unsupported"
	if _, err := svc.CreateDNSRecord(context.Background(), req); !errors.Is(err, ErrDNSCreateInvalid) || *writes != 0 {
		t.Fatal("unsupported action wrote")
	}
}

package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
)

func dnsRecordsTestService(t *testing.T) (*Service, map[string]any, *int) {
	t.Helper()
	svc, _ := pairedMutateService(t)
	row := map[string]any{"pid": "42", "type": "dns", "action": "address", "target": "old.example.test", "resolver": "192.0.2.10", "notes": "existing", "domainExactMatch": true, "scope": []string{"AA:BB:CC:DD:EE:01"}, "tag": []string{"tag:7"}, "future": map[string]any{"private": "SECRET"}}
	writes := new(int)
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		raw, _ := json.Marshal(map[string]any{"policyRules": []any{row}})
		return raw, nil
	})
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype != MTypeCmd || data["item"] != "policy:update" || target != "0.0.0.0" {
			t.Fatal("unexpected operation")
		}
		value := data["value"].(map[string]any)
		for key, field := range value {
			if key != "pid" && key != "target" && key != "resolver" && key != "notes" {
				t.Fatal("unreviewed field sent")
			}
			if key == "notes" && field == "" {
				delete(row, key)
			} else {
				row[key] = field
			}
		}
		row["updatedTime"] = 1700000000
		*writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	return svc, row, writes
}
func TestDNSRecordsPreserveUnknownAndScope(t *testing.T) {
	svc, row, writes := dnsRecordsTestService(t)
	view, err := svc.GetDNSRecords(context.Background())
	if err != nil || len(view.Records) != 1 || !view.Records[0].Writable {
		t.Fatal("read", err)
	}
	domain, answer, notes := "*.NEW.example.test", "2001:db8::1", ""
	patch := DNSRecordsPatch{ID: "42", Revision: view.Records[0].Revision, Domain: &domain, Answer: &answer, Notes: &notes}
	result, err := svc.UpdateDNSRecords(context.Background(), patch)
	if err != nil || !result.Changed || *writes != 1 {
		t.Fatal("apply", err)
	}
	if row["target"] != "*.new.example.test" || row["resolver"] != "2001:db8::1" || row["scope"] == nil || row["tag"] == nil || row["future"] == nil || row["domainExactMatch"] != true {
		t.Fatal("wrong scope")
	}
	if _, ok := row["notes"]; ok {
		t.Fatal("empty notes not removed")
	}
	encoded, _ := json.Marshal(result)
	history, _ := json.Marshal(DNSRecordsHistory(result.Record, patch))
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(history), "SECRET") || strings.Contains(string(history), "AA:BB") {
		t.Fatal("private config leaked")
	}
}
func TestDNSRecordsRejectConflictInvalidAndUncertain(t *testing.T) {
	svc, row, writes := dnsRecordsTestService(t)
	view, _ := svc.GetDNSRecords(context.Background())
	answer := "192.0.2.11"
	row["future"] = "CHANGED"
	if _, err := svc.UpdateDNSRecords(context.Background(), DNSRecordsPatch{ID: "42", Revision: view.Records[0].Revision, Answer: &answer}); !errors.Is(err, ErrDNSRecordsConflict) || *writes != 0 {
		t.Fatal("stale applied")
	}
	view, _ = svc.GetDNSRecords(context.Background())
	for _, bad := range []string{"https://bad.test", "a*/bad.test", "bad..test", "-bad.test", "192.0.2.1"} {
		if _, err := svc.UpdateDNSRecords(context.Background(), DNSRecordsPatch{ID: "42", Revision: view.Records[0].Revision, Domain: &bad}); !errors.Is(err, ErrDNSRecordsInvalid) || *writes != 0 {
			t.Fatal("invalid domain", bad)
		}
	}
	for _, bad := range []string{"1.2.3.999", "host.test", "192.0.2.1,192.0.2.2", "[2001:db8::1]", "fe80::1%eth0"} {
		if _, err := svc.UpdateDNSRecords(context.Background(), DNSRecordsPatch{ID: "42", Revision: view.Records[0].Revision, Answer: &bad}); !errors.Is(err, ErrDNSRecordsInvalid) || *writes != 0 {
			t.Fatal("invalid address", bad)
		}
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		*writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	result, err := svc.UpdateDNSRecords(context.Background(), DNSRecordsPatch{ID: "42", Revision: view.Records[0].Revision, Answer: &answer})
	if !errors.Is(err, ErrDNSRecordsUncertain) || result.Changed || *writes != 1 {
		t.Fatal("ack without readback")
	}
}
func TestDNSRecordsLiteralResolverAndUnsupportedTypes(t *testing.T) {
	state, err := parseDNSRecords([]byte(`{"policyRules":[{"pid":"1","action":"resolve","type":"dns","target":"example.test","resolver":"192.0.2.53"},{"pid":"2","action":"address","type":"re","target":".*","resolver":"192.0.2.5"}]}`))
	if err != nil || len(state.view.Records) != 2 || !state.view.Records[0].Writable || state.view.Records[1].Writable {
		t.Fatal("unsupported rule editable")
	}
	empty, err := parseDNSRecords([]byte(`{"policyRules":[]}`))
	if err != nil || len(empty.view.Records) != 0 {
		t.Fatal("observed empty")
	}
	if _, err := parseDNSRecords([]byte(`{}`)); err == nil {
		t.Fatal("missing inventory defaulted empty")
	}
}

func TestDNSRecordsManagedRulesAndUnknownScopeStayReadOnly(t *testing.T) {
	for _, extra := range []string{`,"method":"auto"`, `,"purpose":"dap"`, `,"scope":false`, `,"parentRgId":12`, `,"tag":[""]`} {
		state, err := parseDNSRecords([]byte(`{"policyRules":[{"pid":"42","action":"address","type":"dns","target":"synthetic.test","resolver":"192.0.2.1"` + extra + `}]}`))
		if err != nil || len(state.view.Records) != 1 || state.view.Records[0].Writable {
			t.Fatalf("managed or unsupported scope became editable: %s", extra)
		}
	}
	svc, row, writes := dnsRecordsTestService(t)
	row["method"] = "auto"
	view, _ := svc.GetDNSRecords(context.Background())
	answer := "192.0.2.11"
	if _, err := svc.UpdateDNSRecords(context.Background(), DNSRecordsPatch{ID: "42", Revision: view.Records[0].Revision, Answer: &answer}); !errors.Is(err, ErrDNSRecordsInvalid) || *writes != 0 {
		t.Fatal("managed record was changed")
	}
}

func TestDNSRecordsTelemetryDoesNotInvalidateConfiguration(t *testing.T) {
	row := map[string]json.RawMessage{"target": json.RawMessage(`"synthetic.test"`), "hitCount": json.RawMessage(`1`)}
	before := string(dnsCanonical(row))
	for _, key := range []string{"hitCount", "lastHitTs", "lastHitFlow", "activatedTime", "lastActivatedTime", "updatedTime"} {
		row[key] = json.RawMessage(`1234`)
	}
	if string(dnsCanonical(row)) != before {
		t.Fatal("runtime metadata changed revision")
	}
	row["scope"] = json.RawMessage(`["AA:BB:CC:DD:EE:01"]`)
	if string(dnsCanonical(row)) == before {
		t.Fatal("scope change missed")
	}
}

func TestDNSRecordsReadBoundsAndDuplicateIdentity(t *testing.T) {
	rows := make([]map[string]any, 257)
	for i := range rows {
		rows[i] = map[string]any{"pid": strconv.Itoa(i + 1), "action": "resolve"}
	}
	raw, _ := json.Marshal(map[string]any{"policyRules": rows})
	state, err := parseDNSRecords(raw)
	if err != nil || len(state.view.Records) != 256 || state.view.Omitted != 1 {
		t.Fatal("DNS inventory bound failed")
	}
	rows[1]["pid"] = rows[0]["pid"]
	raw, _ = json.Marshal(map[string]any{"policyRules": rows[:2]})
	if _, err := parseDNSRecords(raw); !errors.Is(err, ErrDNSRecordsUnavailable) {
		t.Fatal("ambiguous record identity accepted")
	}
}

func TestDNSResolverEditsPreserveActionScopeAndFlags(t *testing.T) {
	svc, row, writes := dnsRecordsTestService(t)
	row["action"] = "resolve"
	row["ipOnly"] = false
	row["cronTime"] = "0 9 * * *"
	row["duration"] = "3600"
	row["disabled"] = "1"
	view, err := svc.GetDNSRecords(context.Background())
	if err != nil || !view.Records[0].Writable {
		t.Fatal("literal resolver should be editable", err)
	}
	resolver := "2001:db8::53"
	result, err := svc.UpdateDNSRecords(context.Background(), DNSRecordsPatch{ID: "42", Revision: view.Records[0].Revision, Answer: &resolver})
	if err != nil || !result.Changed || *writes != 1 || result.Record.Action != "resolve" || result.Record.Answer != resolver {
		t.Fatalf("resolver update %+v %v", result, err)
	}
	if row["action"] != "resolve" || row["domainExactMatch"] != true || row["ipOnly"] != false || row["disabled"] != "1" || row["cronTime"] != "0 9 * * *" || row["scope"] == nil || row["tag"] == nil || row["future"].(map[string]any)["private"] != "SECRET" {
		t.Fatal("resolver edit changed unrelated settings")
	}
	if _, err := svc.DeleteDNSRecord(context.Background(), "42", result.Record.Revision); !errors.Is(err, ErrDNSRecordsInvalid) || *writes != 1 {
		t.Fatal("resolver removal was enabled")
	}
}
func TestDNSResolverUnsupportedFormatsStayReadOnly(t *testing.T) {
	for _, resolver := range []string{"192.0.2.53#5353", "[2001:db8::53]#5353", "dns.example.test", "https://dns.example.test/dns-query", "192.0.2.1,192.0.2.2", "", "SECRETSTAMP"} {
		raw, _ := json.Marshal(map[string]any{"policyRules": []any{map[string]any{"pid": "42", "type": "dns", "action": "resolve", "target": "synthetic.invalid", "resolver": resolver}}})
		state, err := parseDNSRecords(raw)
		if err != nil || len(state.view.Records) != 1 || state.view.Records[0].Writable {
			t.Fatal("unsupported resolver editable", resolver, err)
		}
		if resolver != "" && (!state.view.Records[0].AnswerWithheld || state.view.Records[0].Answer != "") {
			t.Fatal("unsupported resolver value exposed")
		}
		encoded, _ := json.Marshal(state.view)
		if strings.Contains(string(encoded), "SECRETSTAMP") {
			t.Fatal("opaque resolver leaked")
		}
	}
}

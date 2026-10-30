package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestLinkedDomainsFixedIPAndPairing(t *testing.T) {
	svc, _ := pairedMutateService(t)
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		v := data["value"].(map[string]any)
		if mtype != MTypeGet || data["item"] != "linkedDomains" || target != "0.0.0.0" || v["target"] != "192.0.2.1" || v["isDomainPattern"] != false {
			t.Fatal("wrong request")
		}
		return json.RawMessage(`{"code":200,"data":{"domains":["EXAMPLE.TEST","bad name","example.test"],"token":"SECRET"}}`), nil
	})
	v, err := svc.GetLinkedDomains(context.Background(), "192.0.2.1")
	if err != nil || len(v.Domains) != 1 || v.Domains[0] != "example.test" || v.SourceRows != 3 || v.Omitted != 2 {
		t.Fatal(v, err)
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), "SECRET") {
		t.Fatal("private field leaked")
	}
	for _, target := range []string{"example.test", "0.0.0.0", "::", "192.0.2.1/24"} {
		if _, err = svc.GetLinkedDomains(context.Background(), target); err == nil {
			t.Fatal("invalid target accepted")
		}
	}
	if calls != 1 {
		t.Fatal("invalid target reached source")
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		svc.Unpair()
		return json.RawMessage(`{"code":200,"data":{"domains":[]}}`), nil
	})
	if _, err = svc.GetLinkedDomains(context.Background(), "192.0.2.1"); err == nil {
		t.Fatal("stale pairing accepted")
	}
}
func TestLinkedDomainsMalformedAndCap(t *testing.T) {
	for _, bad := range []string{`null`, `[]`, `{}`, `{"domains":null}`} {
		if _, err := parseLinkedDomains(json.RawMessage(bad)); err == nil {
			t.Fatal("malformed accepted")
		}
	}
	rows := make([]string, 101)
	for i := range rows {
		rows[i] = fmt.Sprintf("host%d.example", i)
	}
	raw, _ := json.Marshal(map[string]any{"domains": rows})
	v, err := parseLinkedDomains(raw)
	if err != nil || len(v.Domains) != 100 || v.Omitted != 1 {
		t.Fatal(v, err)
	}
}

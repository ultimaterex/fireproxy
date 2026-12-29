package fwapp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDDNSAllowlistAndUnknownConfiguration(t *testing.T) {
	if ParseDDNS([]byte(`{}`)) != nil {
		t.Fatal("missing DDNS fabricated")
	}
	view := ParseDDNS([]byte(`{"ddns":"Synthetic.Example.invalid.","publicIp":"192.0.2.1","ddnsToken":"SECRET","policy":{"ddns":{"state":false,"v4Enabled":true,"v6Enabled":false,"token":"SECRET"}}}`))
	if view.Hostname != "synthetic.example.invalid" || view.Enabled == nil || *view.Enabled || view.IPv4Enabled == nil || !*view.IPv4Enabled || view.IPv6Enabled == nil || *view.IPv6Enabled {
		t.Fatal("DDNS fields incorrect")
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "192.0.2.1") {
		t.Fatal("secret or purported published address leaked")
	}
	unknown := ParseDDNS([]byte(`{"ddns":"synthetic.example.invalid"}`))
	if unknown.Enabled != nil || unknown.IPv4Enabled != nil || unknown.IPv6Enabled != nil {
		t.Fatal("missing config guessed default")
	}
	for _, value := range []string{"https://user:secret@example.invalid/path", "user@example.invalid", "192.0.2.1:80", "bad..example.invalid", strings.Repeat("a", 64) + ".invalid"} {
		raw, _ := json.Marshal(map[string]string{"ddns": value})
		if ParseDDNS(raw).Hostname != "" {
			t.Fatalf("non-hostname retained %q", value)
		}
	}
}

func TestDDNSCacheCloneAndSnapshotRead(t *testing.T) {
	svc, _ := pairedMutateService(t)
	input := ParseDDNS([]byte(`{"ddns":"synthetic.example.invalid","policy":{"ddns":{"state":true}}}`))
	svc.obsCache.Set(ObservatorySnapshot{DDNS: input}, time.Now())
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		t.Fatal("warm DDNS read fetched init")
		return nil, nil
	})
	view, err := svc.ListDDNS(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	view.DDNS.Hostname = "changed.invalid"
	*view.DDNS.Enabled = false
	cached, _, _ := svc.obsCache.Get()
	if cached.DDNS.Hostname != "synthetic.example.invalid" || !*cached.DDNS.Enabled {
		t.Fatal("response mutated cache")
	}
}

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
	input := ParseDDNS([]byte(`{"ddns":"synthetic.example.invalid","policy":{"ddns":{"state":true,"wanUUID":"wan-one"}},"networkProfiles":{"wan-one":{"type":"wan","intf":"eth0"}}}`))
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
	view.DDNS.WANBinding.WAN.ID = "changed"
	cached, _, _ := svc.obsCache.Get()
	if cached.DDNS.Hostname != "synthetic.example.invalid" || !*cached.DDNS.Enabled || cached.DDNS.WANBinding.WAN.ID != "wan-one" {
		t.Fatal("response mutated cache")
	}
}

func TestDDNSPassiveConfiguredWANBinding(t *testing.T) {
	profiles := `,"networkProfiles":{"wan-one":{"uuid":"wan-one","type":"wan","intf":"eth0","name":"Synthetic WAN"},"lan":{"uuid":"lan","type":"lan","intf":"br0"}}`
	for _, tc := range []struct {
		policy, inventory, mode string
		resolved, override      bool
	}{
		{`{}`, profiles, "automatic", false, false},
		{`{"wanUUID":"wan-one"}`, profiles, "wan", true, false},
		{`{"wanUUID":"wan-one","wanIP":"SECRET_ADDRESS"}`, profiles, "wan", true, true},
		{`{"wanUUID":"SECRET_SELECTOR"}`, profiles, "unreported", false, false},
		{`{"wanUUID":"lan"}`, profiles, "unreported", false, false},
		{`{"wanUUID":"wan-one"}`, "", "unreported", false, false},
		{`{"wanUUID":{"secret":"SECRET_SELECTOR"},"wanIP":[]}`, profiles, "unreported", false, true},
	} {
		view := ParseDDNS([]byte(`{"policy":{"ddns":` + tc.policy + `}` + tc.inventory + `,"ddnsToken":"SECRET_TOKEN","publicIp":"SECRET_PUBLIC"}`))
		if view.WANBinding == nil || view.WANBinding.Mode != tc.mode || (view.WANBinding.WAN != nil) != tc.resolved || view.WANBinding.AddressOverride != tc.override {
			t.Fatalf("binding mismatch for %s: %+v", tc.policy, view.WANBinding)
		}
		encoded, _ := json.Marshal(view)
		if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "wanIP") || strings.Contains(string(encoded), "publicIp") {
			t.Fatal("binding exposed unvalidated selector, override value or publication assumption")
		}
		if tc.resolved {
			clone := cloneDDNSView(view)
			clone.WANBinding.WAN.ID = "changed"
			clone.WANBinding.AddressOverride = !tc.override
			if view.WANBinding.WAN.ID != "wan-one" || view.WANBinding.AddressOverride != tc.override {
				t.Fatal("nested binding aliases cache")
			}
		}
	}
	for _, raw := range []string{`{"ddns":"synthetic.invalid"}`, `{"policy":{"ddns":null}}`, `{"policy":{"ddns":[]}}`, `{"policy":{"ddns":false}}`} {
		if view := ParseDDNS([]byte(raw)); view == nil || view.WANBinding != nil {
			t.Fatal("missing/malformed policy inferred automatic selection")
		}
	}
}

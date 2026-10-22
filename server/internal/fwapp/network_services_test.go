package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestNetworkServicesUnknownZeroAndSecrets(t *testing.T) {
	if ParseNetworkServices([]byte(`{}`)) != nil {
		t.Fatal("absent service read became reported")
	}
	unknown := ParseNetworkServices([]byte(`{"runtimeFeatures":{},"dohConfig":{}}`))
	if unknown == nil || unknown.DoH.FeatureEnabled != nil || unknown.SelectedResolvers != nil || unknown.CustomResolverCount != nil || unknown.RADIUSClientEntries != nil {
		t.Fatal("unknown became zero/off")
	}
	raw := []byte(`{"runtimeFeatures":{"doh":true,"unbound":false,"ntp_redirect":true,"freeradius_server":false},"runtimeDynamicFeatures":{"doh":"0"},"policy":{"doh":{"state":false},"ntp_redirect":true,"freeradius_server":{"radius":{"clients":[],"users":[{"username":"PRIVATEUSER","passwd":"PASSWORD"}],"secret":"SHAREDSECRET"}}},"dohConfig":{"selectedServers":["cloudflare","https://name:TOKEN@resolver.example/dns-query?key=SECRET","cloudflare"],"allServers":["cloudflare","dns.google"],"customizedServers":[{"name":"private","stamp":"SECRETSTAMP"}],"killSwitch":false},"unboundConfig":{"vpnClient":{"state":false,"profileId":"VPNSECRET"},"killSwitch":true},"extension":{"ntp":{"localServerStatus":0}},"ddnsToken":"DDNSSECRET"}`)
	view := ParseNetworkServices(raw)
	if view == nil || view.DoH.FeatureEnabled == nil || !*view.DoH.FeatureEnabled || view.DoH.GlobalPolicy == nil || *view.DoH.GlobalPolicy || view.Unbound.FeatureEnabled == nil || *view.Unbound.FeatureEnabled {
		t.Fatal("feature/policy conflated")
	}
	if len(view.SelectedResolvers) != 1 || view.SelectedResolvers[0] != "cloudflare" || view.WithheldResolverLabels != 1 {
		t.Fatal("resolver label allowlist")
	}
	if view.CustomResolverCount == nil || *view.CustomResolverCount != 1 || view.RADIUSClientEntries == nil || *view.RADIUSClientEntries != 0 || view.RADIUSUserEntries == nil || *view.RADIUSUserEntries != 1 {
		t.Fatal("explicit entry counts lost")
	}
	if view.NTPServerAvailable == nil || *view.NTPServerAvailable || view.UnboundVPNClient == nil || *view.UnboundVPNClient {
		t.Fatal("explicit false lost")
	}
	encoded, _ := json.Marshal(view)
	for _, secret := range []string{"TOKEN", "SECRET", "PRIVATEUSER", "PASSWORD", "VPNSECRET"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("secret leaked: %s", secret)
		}
	}
}

func TestNetworkServicesCacheCloneAndReadOnly(t *testing.T) {
	svc, _ := pairedMutateService(t)
	input := ParseNetworkServices([]byte(`{"runtimeFeatures":{"doh":true},"dohConfig":{"selectedServers":["cloudflare"],"customizedServers":[]},"policy":{"freeradius_server":{"radius":{"clients":[]}}}}`))
	svc.obsCache.Set(ObservatorySnapshot{Services: input}, time.Now())
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		t.Fatal("warm services read fetched init")
		return nil, nil
	})
	view, err := svc.ListNetworkServices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	view.Services.SelectedResolvers[0] = "changed"
	*view.Services.DoH.FeatureEnabled = false
	*view.Services.CustomResolverCount = 9
	*view.Services.RADIUSClientEntries = 9
	cached, _, _ := svc.obsCache.Get()
	if cached.Services.SelectedResolvers[0] != "cloudflare" || !*cached.Services.DoH.FeatureEnabled || *cached.Services.CustomResolverCount != 0 || *cached.Services.RADIUSClientEntries != 0 {
		t.Fatal("response mutated cache")
	}
	if err := svc.Unpair(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ListNetworkServices(context.Background()); err == nil {
		t.Fatal("unpaired services exposed")
	}
}

func TestNTPNetworkScopeStatesAndAllowlist(t *testing.T) {
	raw := []byte(`{"networkProfiles":{"a":{"name":"Synthetic LAN","policy":{"ntp_redirect":true,"vpnSecret":"PRIVATE"}},"b":{"intf":"br-test","policy":{"ntp_redirect":false}},"c":{"policy":{"ntp_redirect":null}},"d":{"policy":{}},"e":{},"f":{"policy":{"ntp_redirect":{"state":null,"secret":"PRIVATE"}}},"g":{"policy":{"ntp_redirect":{"state":true}}},"h":{"policy":{"ntp_redirect":{}}},"i":{"policy":{"ntp_redirect":"false"}}},"hosts":[{"policy":{"ntp_redirect":true}}]}`)
	view := ParseNetworkServices(raw)
	want := []string{"on", "inherit", "exclude", "unset", "unknown", "exclude", "on", "unknown", "unknown"}
	if view == nil || len(view.NTPNetworks) != len(want) {
		t.Fatalf("missing networks: %#v", view)
	}
	for i, state := range want {
		if view.NTPNetworks[i].State != state {
			t.Fatalf("network %d: got %s want %s", i, view.NTPNetworks[i].State, state)
		}
	}
	if view.NTPNetworks[1].Label != "br-test" || view.NTPNetworks[2].Label != "c" {
		t.Fatal("identity fallback lost")
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "PRIVATE") || strings.Contains(string(encoded), "vpnSecret") {
		t.Fatal("arbitrary network policy leaked")
	}
	clone := cloneNetworkServicesView(view)
	clone.NTPNetworks[0].Label = "changed"
	if view.NTPNetworks[0].Label != "Synthetic LAN" {
		t.Fatal("network response aliases cache")
	}
	for _, raw := range []string{`{}`, `{"networkProfiles":null}`, `{"networkProfiles":[]}`} {
		if ParseNetworkServices([]byte(raw)) != nil && ParseNetworkServices([]byte(raw)).NTPNetworks != nil {
			t.Fatal("unavailable became empty")
		}
	}
	empty := ParseNetworkServices([]byte(`{"networkProfiles":{}}`))
	if empty == nil || empty.NTPNetworks == nil || len(empty.NTPNetworks) != 0 {
		t.Fatal("known empty became unknown")
	}
}
func TestNTPNetworkScopeBounds(t *testing.T) {
	profiles := map[string]any{}
	for i := 0; i < 515; i++ {
		profiles[fmt.Sprintf("network-%04d", i)] = map[string]any{"name": strings.Repeat("x", 2000), "policy": map[string]any{}}
	}
	raw, _ := json.Marshal(map[string]any{"networkProfiles": profiles})
	view := ParseNetworkServices(raw)
	if len(view.NTPNetworks) != 512 || view.NTPNetworksOmitted != 3 || len(view.NTPNetworks[0].Label) > 600 {
		t.Fatal("scope bounds lost")
	}
}

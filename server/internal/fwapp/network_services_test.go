package fwapp

import (
	"context"
	"encoding/json"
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

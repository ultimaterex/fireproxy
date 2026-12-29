package fwapp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProtectInputsIndependentStrictPolicyAndRuntime(t *testing.T) {
	view := parseProtectionInit([]byte(`{"policy":{"dns_proxy":{"strict":true,"default":"SECRET"}},"runtimeFeatures":{"dns_proxy":false,"dap":true},"guardianBiz":{"type":"msp","id":"SECRET","name":"SECRET","plan":"SECRET","jwtToken":"SECRET"}}`))
	inputs := view.ProtectInputs
	if inputs == nil || inputs.DNSRuntimeEnabled == nil || *inputs.DNSRuntimeEnabled || inputs.DNSStrictPolicy == nil || !*inputs.DNSStrictPolicy || inputs.MSPAssociationReported == nil || !*inputs.MSPAssociationReported {
		t.Fatalf("inputs lost %+v", inputs)
	}
	raw, _ := json.Marshal(view)
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "jwtToken") || strings.Contains(string(raw), "engine_mode") {
		t.Fatal("private context or inferred mode escaped")
	}
	copy := cloneProtectionView(view)
	*copy.ProtectInputs.DNSStrictPolicy = false
	*copy.ProtectInputs.MSPAssociationReported = false
	if !*inputs.DNSStrictPolicy || !*inputs.MSPAssociationReported {
		t.Fatal("mutable inputs shared with cache")
	}
	view = parseProtectionInit([]byte(`{"policy":{"dns_proxy":{"strict":false}},"runtimeDynamicFeatures":{"dns_proxy":"1"}}`))
	if view.ProtectInputs.DNSStrictPolicy == nil || *view.ProtectInputs.DNSStrictPolicy || view.ProtectInputs.DNSRuntimeEnabled == nil || !*view.ProtectInputs.DNSRuntimeEnabled {
		t.Fatal("false strict policy or dynamic runtime lost")
	}
}

func TestProtectInputsUnknownDoesNotMeanDefaultOrUnmanaged(t *testing.T) {
	for _, raw := range []string{`{"policy":{"dns_proxy":{"strict":"true"}},"runtimeFeatures":{"dap":true}}`, `{"guardianBiz":{"type":"msp"}}`, `{"guardianBiz":{"type":"support","id":"private"}}`, `{"guardianBiz":null}`, `{"guardianBiz":{"type":"msp","id":false}}`, `{"guardianBiz":{"type":"msp","id":"  "}}`, `{"mspData":{"plan":"paid","optimizer":true},"policy":{"dns_proxy":true}}`} {
		view := parseProtectionInit([]byte(raw))
		if view != nil && view.ProtectInputs != nil {
			t.Fatalf("unverified input accepted: %s", raw)
		}
	}
	view := parseProtectionInit([]byte(`{"guardianBiz":{"type":"msp","id":42}}`))
	if view == nil || view.ProtectInputs == nil || view.ProtectInputs.MSPAssociationReported == nil {
		t.Fatal("numeric association identity not recognized")
	}
}

package fwapp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDAPStateEventsSanitizedAndBounded(t *testing.T) {
	raw := []byte(`{"latestAllStateEvents":{"dap_state:02:00:00:00:00:01":{"state_type":"dap_state","labels":{"state":"optimizing","mac":"SECRET"}},"dap_state:02:00:00:00:00:02":{"state_type":"dap_state","labels":{"state":"future SECRET"}},"dap_state:bad":{"state_type":"dap_state","labels":{"state":"learning"}},"dns:x":{"labels":{"state":"SECRET"}}}}`)
	v := parseProtectionInit(raw)
	if v == nil || v.DAPStateEvents == nil || v.DAPStateEvents.Reported != 2 || v.DAPStateEvents.Optimizing != 1 || v.DAPStateEvents.Unknown != 1 || v.DAPStateEvents.Omitted != 1 {
		t.Fatalf("%+v", v)
	}
	b, _ := json.Marshal(cloneProtectionView(v))
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), "02:00:") {
		t.Fatal("private event data leaked")
	}
	v = parseProtectionInit([]byte(`{"latestAllStateEvents":{}}`))
	if v == nil || v.DAPStateEvents == nil || v.DAPStateEvents.Reported != 0 {
		t.Fatal("missing empty distinction")
	}
}

package fwapp

import (
	"encoding/json"
	"testing"
)

func TestDAPRuntimeIsIndependentFromBackgroundAndDeviceState(t *testing.T) {
	for _, tc := range []struct {
		raw       string
		known, on bool
	}{{`{"runtimeFeatures":{"dap":false,"dap_bg_task":true},"runtimeDynamicFeatures":{"dap":"1"}}`, true, false}, {`{"runtimeDynamicFeatures":{"dap":"1"}}`, true, true}, {`{"runtimeDynamicFeatures":{"dap":"0"}}`, true, false}, {`{"runtimeFeatures":{"dap_bg_task":true}}`, false, false}, {`{"runtimeFeatures":{"dap":"unsupported"}}`, false, false}} {
		view := parseProtectionInit([]byte(tc.raw))
		if view == nil || (view.DAPRuntimeEnabled != nil) != tc.known || tc.known && *view.DAPRuntimeEnabled != tc.on {
			t.Fatalf("DAP runtime %+v", view)
		}
		clone := cloneProtectionView(view)
		if tc.known {
			*clone.DAPRuntimeEnabled = !*clone.DAPRuntimeEnabled
			if *view.DAPRuntimeEnabled != tc.on {
				t.Fatal("DAP runtime pointer escaped cache")
			}
		}
	}
}
func TestInitDAPPolicyAndCachedTimestamp(t *testing.T) {
	devices := parseInitDevices([]rawObsHost{{MAC: "02:00:00:00:00:01", Policy: json.RawMessage(`{"dap":{"state":"learning","lastUpdated":1700000000,"learnedCount":0},"password":"SECRET"}`)}})
	if len(devices) != 1 || devices[0].DAP == nil || devices[0].DAP.UpdatedAt == nil || *devices[0].DAP.UpdatedAt != 1700000000 || !devices[0].DAP.CountCoverage["learned"] || devices[0].DAP.CountCoverage["trusted"] {
		t.Fatal("init DAP metadata discarded or inferred")
	}
	clone := cloneObservatoryDevice(devices[0])
	*clone.DAP.UpdatedAt = 1
	clone.DAP.CountCoverage["trusted"] = true
	if *devices[0].DAP.UpdatedAt != 1700000000 || devices[0].DAP.CountCoverage["trusted"] {
		t.Fatal("cached DAP metadata shared mutable values")
	}
}

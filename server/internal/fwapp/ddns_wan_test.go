package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func ddnsWANTestService(t *testing.T) (*Service, map[string]any, map[string]any, *int) {
	svc, policy, writes := ddnsTestService(t)
	profiles := map[string]any{"wan-one": map[string]any{"uuid": "wan-one", "type": "wan", "intf": "eth0"}, "wan-two": map[string]any{"uuid": "wan-two", "type": "wan", "intf": "eth1"}, "lan": map[string]any{"uuid": "lan", "type": "lan", "intf": "br0"}}
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		raw, _ := json.Marshal(map[string]any{"policy": policy, "networkProfiles": profiles})
		return raw, nil
	})
	return svc, policy, profiles, writes
}
func TestDDNSWANSelectionPreservesPolicyAndWithholdsAddress(t *testing.T) {
	svc, policy, _, writes := ddnsWANTestService(t)
	view, err := svc.GetDDNSConfig(context.Background())
	if err != nil || len(view.WANs) != 2 || !view.WANSelectionAvailable || !view.AddressOverride || view.WANMode != "unreported" || view.WANID != "" {
		t.Fatalf("view %+v %v", view, err)
	}
	raw, _ := json.Marshal(view)
	if strings.Contains(string(raw), "PRIVATE") {
		t.Fatal("private selector exposed")
	}
	patch := DDNSConfigPatch{Revision: view.Revision, WANSelection: &DDNSWANSelection{Mode: "wan", ID: "wan-two"}}
	if _, err := svc.UpdateDDNSConfig(context.Background(), patch); !errors.Is(err, ErrDDNSConfigInvalid) || *writes != 0 {
		t.Fatal("override silently removed")
	}
	patch.ClearAddressOverride = true
	result, err := svc.UpdateDDNSConfig(context.Background(), patch)
	if err != nil || !result.Changed || *writes != 1 || result.View.WANID != "wan-two" || result.View.AddressOverride {
		t.Fatalf("write %+v %v", result, err)
	}
	ddns := policy["ddns"].(map[string]any)
	if _, exists := ddns["wanIP"]; exists {
		t.Fatal("override retained")
	}
	if ddns["opaque"].(map[string]any)["number"] != json.Number("9007199254740993") || ddns["v4Enabled"] != false {
		t.Fatal("policy lost")
	}
	history, _ := json.Marshal(DDNSConfigHistory(result.View, patch))
	if string(history) != `{"address_override":false,"wan_mode":"wan"}` {
		t.Fatalf("history %s", history)
	}
	auto := DDNSConfigPatch{Revision: result.View.Revision, WANSelection: &DDNSWANSelection{Mode: "automatic"}}
	result, err = svc.UpdateDDNSConfig(context.Background(), auto)
	if err != nil || !result.Changed || result.View.WANMode != "automatic" || *writes != 2 {
		t.Fatal("automatic not stored")
	}
	if _, exists := policy["ddns"].(map[string]any)["wanUUID"]; exists {
		t.Fatal("WAN selector not removed")
	}
}
func TestDDNSWANInventoryConflictsAndRejectsInvalidSelections(t *testing.T) {
	svc, _, profiles, writes := ddnsWANTestService(t)
	view, _ := svc.GetDDNSConfig(context.Background())
	for _, sel := range []DDNSWANSelection{{Mode: "wan", ID: "lan"}, {Mode: "wan", ID: "missing"}, {Mode: "automatic", ID: "wan-one"}, {Mode: "other"}} {
		if _, err := svc.UpdateDDNSConfig(context.Background(), DDNSConfigPatch{Revision: view.Revision, WANSelection: &sel, ClearAddressOverride: true}); !errors.Is(err, ErrDDNSConfigInvalid) || *writes != 0 {
			t.Fatal("invalid selection accepted")
		}
	}
	if _, err := svc.UpdateDDNSConfig(context.Background(), DDNSConfigPatch{Revision: view.Revision, ClearAddressOverride: true}); !errors.Is(err, ErrDDNSConfigInvalid) {
		t.Fatal("standalone clearing accepted")
	}
	delete(profiles, "wan-two")
	if _, err := svc.UpdateDDNSConfig(context.Background(), DDNSConfigPatch{Revision: view.Revision, WANSelection: &DDNSWANSelection{Mode: "wan", ID: "wan-two"}, ClearAddressOverride: true}); !errors.Is(err, ErrDDNSConfigConflict) || *writes != 0 {
		t.Fatal("disappeared WAN wrote")
	}
}
func TestDDNSWANMalformedInventoryDoesNotBlockUnrelatedBooleanEdits(t *testing.T) {
	for _, profiles := range []string{`null`, `[]`, `{"one":{"uuid":"different","type":"wan","intf":"eth0"}}`, `{"one":{"type":"wan","intf":""}}`} {
		state, err := parseDDNSConfig([]byte(`{"policy":{"ddns":{"wanUUID":{"unknown":"shape"},"wanIP":[]}},"networkProfiles":` + profiles + `}`))
		if err != nil || state.view.WANSelectionAvailable || !state.view.AddressOverride || state.view.WANMode != "unreported" {
			t.Fatal("malformed inventory/default fabricated")
		}
		if err := applyDDNSWANSelection(state.policy, state.view, DDNSConfigPatch{WANSelection: &DDNSWANSelection{Mode: "automatic"}, ClearAddressOverride: true}); !errors.Is(err, ErrDDNSConfigInvalid) {
			t.Fatal("unavailable inventory writable")
		}
		if err := applyDDNSWANSelection(state.policy, state.view, DDNSConfigPatch{}); err != nil {
			t.Fatal("unrelated edit blocked")
		}
	}
}
func TestDDNSWANDisappearanceAfterWriteIsUncertainOnce(t *testing.T) {
	svc, policy, profiles, writes := ddnsWANTestService(t)
	view, _ := svc.GetDDNSConfig(context.Background())
	svc.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
		*writes++
		policy["ddns"] = data["value"].(map[string]any)["ddns"]
		delete(profiles, "wan-two")
		return json.RawMessage(`{"code":200}`), nil
	})
	_, err := svc.UpdateDDNSConfig(context.Background(), DDNSConfigPatch{Revision: view.Revision, WANSelection: &DDNSWANSelection{Mode: "wan", ID: "wan-two"}, ClearAddressOverride: true})
	if !errors.Is(err, ErrDDNSConfigUncertain) || *writes != 1 {
		t.Fatal("missing selected WAN confirmed/retried")
	}
}

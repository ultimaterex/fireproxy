package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func ddnsTestService(t *testing.T) (*Service, map[string]any, *int) {
	t.Helper()
	svc, _ := pairedMutateService(t)
	policy := map[string]any{"ddns": map[string]any{"state": true, "v4Enabled": false, "wanUUID": "PRIVATE_WAN", "wanIP": "PRIVATE_IP", "opaque": map[string]any{"number": json.Number("9007199254740993")}}, "ssh": "SECRET"}
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		raw, _ := json.Marshal(map[string]any{"policy": policy})
		return raw, nil
	})
	writes := new(int)
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype != MTypeSet || data["item"] != "policy" || target != "0.0.0.0" {
			t.Fatal("unexpected operation")
		}
		value := data["value"].(map[string]any)
		if len(value) != 1 || value["ddns"] == nil {
			t.Fatal("wrong scope")
		}
		policy["ddns"] = value["ddns"]
		*writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	return svc, policy, writes
}
func TestDDNSConfigPreservesFieldsAndExplicitUnknowns(t *testing.T) {
	svc, policy, writes := ddnsTestService(t)
	view, err := svc.GetDDNSConfig(context.Background())
	if err != nil || view.Enabled == nil || !*view.Enabled || view.V4Enabled == nil || *view.V4Enabled || view.V6Enabled != nil {
		t.Fatal("explicit values defaulted")
	}
	raw, _ := json.Marshal(view)
	if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), "opaque") {
		t.Fatal("private policy leaked")
	}
	off := false
	result, err := svc.UpdateDDNSConfig(context.Background(), DDNSConfigPatch{Revision: view.Revision, V6Enabled: &off})
	if err != nil || !result.Changed || *writes != 1 {
		t.Fatalf("update %v %+v", err, result)
	}
	ddns := policy["ddns"].(map[string]any)
	if ddns["wanUUID"] != "PRIVATE_WAN" || ddns["wanIP"] != "PRIVATE_IP" || ddns["opaque"].(map[string]any)["number"] != json.Number("9007199254740993") || policy["ssh"] != "SECRET" {
		t.Fatal("unknown values lost")
	}
	history, _ := json.Marshal(DDNSConfigHistory(result.View, DDNSConfigPatch{V6Enabled: &off}))
	if string(history) != `{"v6_enabled":false}` {
		t.Fatalf("history scope %s", history)
	}
	result, err = svc.UpdateDDNSConfig(context.Background(), DDNSConfigPatch{Revision: result.View.Revision, V6Enabled: &off})
	if err != nil || result.Changed || *writes != 1 {
		t.Fatal("no-op sent write")
	}
}
func TestDDNSConfigRejectsMissingMalformedAndConflictingPolicy(t *testing.T) {
	for _, raw := range []string{`{}`, `{"policy":{"ddns":null}}`, `{"policy":{"ddns":true}}`, `{"policy":{"ddns":[]}}`} {
		if _, err := parseDDNSConfig([]byte(raw)); !errors.Is(err, ErrDDNSConfigUnavailable) {
			t.Fatal("missing policy became writable")
		}
	}
	state, err := parseDDNSConfig([]byte(`{"policy":{"ddns":{"state":null,"v4Enabled":"false"}}}`))
	if err != nil || state.view.Enabled != nil || state.view.V4Enabled != nil {
		t.Fatal("unsupported states defaulted")
	}
	svc, policy, writes := ddnsTestService(t)
	view, _ := svc.GetDDNSConfig(context.Background())
	off := false
	if _, err := svc.UpdateDDNSConfig(context.Background(), DDNSConfigPatch{Revision: "bad", Enabled: &off}); !errors.Is(err, ErrDDNSConfigInvalid) {
		t.Fatal("invalid revision")
	}
	policy["ddns"].(map[string]any)["opaque"] = "CHANGED"
	if _, err := svc.UpdateDDNSConfig(context.Background(), DDNSConfigPatch{Revision: view.Revision, Enabled: &off}); !errors.Is(err, ErrDDNSConfigConflict) || *writes != 0 {
		t.Fatal("stale revision wrote")
	}
}
func TestDDNSConfigRequiresReadbackAndDoesNotRetry(t *testing.T) {
	for _, sendFailure := range []bool{false, true} {
		svc, _, writes := ddnsTestService(t)
		view, _ := svc.GetDDNSConfig(context.Background())
		off := false
		svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
			*writes++
			if sendFailure {
				return nil, errors.New("SECRET transport")
			}
			return json.RawMessage(`{"code":200}`), nil
		})
		result, err := svc.UpdateDDNSConfig(context.Background(), DDNSConfigPatch{Revision: view.Revision, Enabled: &off})
		if !errors.Is(err, ErrDDNSConfigUncertain) || result.Changed || *writes != 1 || strings.Contains(err.Error(), "SECRET") {
			t.Fatal("unverified write accepted or retried")
		}
	}
}

package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func adBlockTestService(t *testing.T) (*Service, map[string]any, *int) {
	t.Helper()
	svc, _ := pairedMutateService(t)
	policy := map[string]any{"adblock_ext": map[string]any{"fastmode": false, "future": "SECRET_EXTENSION", "userconfig": map[string]any{"ads-adv": "off", "other": "SECRET_FILTER"}}, "adblock": true, "other": "SECRET_POLICY"}
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		raw, _ := json.Marshal(map[string]any{"policy": policy})
		return raw, nil
	})
	writes := new(int)
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype != MTypeSet || target != "0.0.0.0" || data["item"] != "policy" {
			t.Fatal("unexpected operation")
		}
		value := data["value"].(map[string]any)
		if len(value) != 1 || value["adblock_ext"] == nil {
			t.Fatal("unrelated policy write")
		}
		policy["adblock_ext"] = value["adblock_ext"]
		*writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	return svc, policy, writes
}
func TestAdBlockModePreservesOpaqueConfiguration(t *testing.T) {
	svc, policy, writes := adBlockTestService(t)
	view, err := svc.GetAdBlockConfig(context.Background())
	if err != nil || view.Mode != "default" {
		t.Fatal("read mode", err)
	}
	result, err := svc.UpdateAdBlockConfig(context.Background(), AdBlockConfigPatch{Revision: view.Revision, Mode: "strict"})
	if err != nil || !result.Changed || *writes != 1 || result.View.Mode != "strict" {
		t.Fatal("apply mode", err)
	}
	config := policy["adblock_ext"].(map[string]any)
	user := config["userconfig"].(map[string]any)
	if config["fastmode"] != false || config["future"] != "SECRET_EXTENSION" || user["other"] != "SECRET_FILTER" || user["ads-adv"] != "on" || policy["adblock"] != true || policy["other"] != "SECRET_POLICY" {
		t.Fatal("unrelated settings changed")
	}
	encoded, _ := json.Marshal(result)
	history, _ := json.Marshal(AdBlockConfigHistory(result.View))
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(history), "SECRET") || strings.Contains(string(history), "revision") {
		t.Fatal("private fields leaked")
	}
	again, err := svc.UpdateAdBlockConfig(context.Background(), AdBlockConfigPatch{Revision: result.View.Revision, Mode: "strict"})
	if err != nil || again.Changed || *writes != 1 {
		t.Fatal("no-op wrote")
	}
}
func TestAdBlockConflictValidationAndUncertainty(t *testing.T) {
	svc, policy, writes := adBlockTestService(t)
	view, _ := svc.GetAdBlockConfig(context.Background())
	policy["adblock_ext"].(map[string]any)["future"] = "CHANGED"
	if _, err := svc.UpdateAdBlockConfig(context.Background(), AdBlockConfigPatch{Revision: view.Revision, Mode: "strict"}); !errors.Is(err, ErrAdBlockConflict) || *writes != 0 {
		t.Fatal("stale write")
	}
	view, _ = svc.GetAdBlockConfig(context.Background())
	for _, mode := range []string{"", "on", "anything"} {
		if _, err := svc.UpdateAdBlockConfig(context.Background(), AdBlockConfigPatch{Revision: view.Revision, Mode: mode}); !errors.Is(err, ErrAdBlockInvalid) || *writes != 0 {
			t.Fatal("invalid wrote")
		}
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		*writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	result, err := svc.UpdateAdBlockConfig(context.Background(), AdBlockConfigPatch{Revision: view.Revision, Mode: "strict"})
	if !errors.Is(err, ErrAdBlockUncertain) || result.Changed || *writes != 1 {
		t.Fatal("ack treated as readback")
	}
}
func TestAdBlockMissingConfigUnavailableAndUnknownMode(t *testing.T) {
	for _, raw := range []string{`{}`, `{"policy":{"adblock_ext":null}}`, `{"policy":{"adblock_ext":{"fastmode":true}}}`, `{"policy":{"adblock_ext":{"userconfig":null}}}`} {
		if _, err := parseAdBlockConfig([]byte(raw)); !errors.Is(err, ErrAdBlockUnavailable) {
			t.Fatal("invented config", raw)
		}
	}
	svc, policy, writes := adBlockTestService(t)
	delete(policy["adblock_ext"].(map[string]any)["userconfig"].(map[string]any), "ads-adv")
	view, err := svc.GetAdBlockConfig(context.Background())
	if err != nil || view.Mode != "" {
		t.Fatal("unknown defaulted")
	}
	result, err := svc.UpdateAdBlockConfig(context.Background(), AdBlockConfigPatch{Revision: view.Revision, Mode: "default"})
	if err != nil || !result.Changed || *writes != 1 {
		t.Fatal("explicit default not applied")
	}
}

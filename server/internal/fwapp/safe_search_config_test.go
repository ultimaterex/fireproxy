package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func safeSearchFixture(config map[string]any) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"code": 200, "data": config})
	return raw
}
func TestSafeSearchConfigPreservesHiddenAndLegacyFields(t *testing.T) {
	svc, _ := pairedMutateService(t)
	config := map[string]any{"google": "on", "youtube": "on", "bing": "future-mode", "future": map[string]any{"token": "SECRET", "large": json.Number("9007199254740993")}}
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if data["item"] != "safeSearchConfig" || target != "0.0.0.0" {
			t.Fatal("unrelated request")
		}
		if mtype == MTypeGet {
			return safeSearchFixture(config), nil
		}
		if mtype != MTypeSet {
			t.Fatal("unexpected operation")
		}
		writes++
		config = data["value"].(map[string]any)
		return json.RawMessage(`{"code":200}`), nil
	})
	before, err := svc.GetSafeSearchConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(before)
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "future-mode") || strings.Contains(string(raw), "9007199") {
		t.Fatal("unexposed config leaked")
	}
	result, err := svc.UpdateSafeSearchConfig(context.Background(), SafeSearchConfigPatch{Revision: before.Revision, Platforms: map[string]string{"google": "off", "brave": "on"}})
	if err != nil || !result.Changed || writes != 1 {
		t.Fatalf("result %+v err %v writes %d", result, err, writes)
	}
	if config["youtube"] != "on" || config["bing"] != "future-mode" || config["future"].(map[string]any)["large"] != json.Number("9007199254740993") {
		t.Fatal("untouched config changed")
	}
	history, _ := json.Marshal(SafeSearchConfigHistory(result.View, SafeSearchConfigPatch{Platforms: map[string]string{"google": "off"}}))
	if string(history) != `{"google":"off"}` {
		t.Fatalf("history %s", history)
	}
	if _, err := svc.UpdateSafeSearchConfig(context.Background(), SafeSearchConfigPatch{Revision: before.Revision, Platforms: map[string]string{"google": "on"}}); !errors.Is(err, ErrSafeSearchConflict) || writes != 1 {
		t.Fatal("stale draft wrote")
	}
	if _, err := svc.UpdateSafeSearchConfig(context.Background(), SafeSearchConfigPatch{Revision: result.View.Revision, Platforms: map[string]string{"google": "off"}}); err != nil || writes != 1 {
		t.Fatal("no-op wrote")
	}
}
func TestSafeSearchConfigRejectsInvalidAndDoesNotRetry(t *testing.T) {
	svc, _ := pairedMutateService(t)
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, _ map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			return safeSearchFixture(map[string]any{"google": "on"}), nil
		}
		writes++
		return nil, errors.New("SECRET transport")
	})
	before, _ := svc.GetSafeSearchConfig(context.Background())
	for _, changes := range []map[string]string{{"google": "strict"}, {"youtube": "on"}, {"future": "off"}, {"bing": ""}} {
		if _, err := svc.UpdateSafeSearchConfig(context.Background(), SafeSearchConfigPatch{Revision: before.Revision, Platforms: changes}); !errors.Is(err, ErrSafeSearchInvalid) || writes != 0 {
			t.Fatal("invalid edit wrote")
		}
	}
	if _, err := svc.UpdateSafeSearchConfig(context.Background(), SafeSearchConfigPatch{Revision: before.Revision, Platforms: map[string]string{"google": "off"}}); !errors.Is(err, ErrSafeSearchUncertain) || writes != 1 || strings.Contains(err.Error(), "SECRET") {
		t.Fatal("uncertain outcome retried or raw error exposed")
	}
}
func TestSafeSearchConfigAcknowledgementRequiresReadback(t *testing.T) {
	svc, _ := pairedMutateService(t)
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, _ map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			return safeSearchFixture(map[string]any{"google": "on"}), nil
		}
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	before, _ := svc.GetSafeSearchConfig(context.Background())
	result, err := svc.UpdateSafeSearchConfig(context.Background(), SafeSearchConfigPatch{Revision: before.Revision, Platforms: map[string]string{"google": "off"}})
	if !errors.Is(err, ErrSafeSearchUncertain) || writes != 1 || result.Changed {
		t.Fatal("acknowledgement treated as readback")
	}
}
func TestSafeSearchConfigUnknownAndUnavailable(t *testing.T) {
	for _, raw := range []string{`null`, `[]`, `{"code":200,"data":null}`} {
		if _, err := parseSafeSearchConfig(json.RawMessage(raw)); !errors.Is(err, ErrSafeSearchUnavailable) {
			t.Fatalf("accepted %s", raw)
		}
	}
	state, err := parseSafeSearchConfig(safeSearchFixture(map[string]any{"youtube": "on", "google": nil, "bing": "strict"}))
	if err != nil || len(state.view.Platforms) != 3 || state.view.Platforms[0].Mode != "" || state.view.Platforms[1].Mode != "" || state.view.Platforms[2].Mode != "on" {
		t.Fatalf("unknown/legacy values %+v %v", state.view, err)
	}
}

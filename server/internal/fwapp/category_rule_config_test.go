package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func categoryConfigFixture() map[string]any {
	return map[string]any{"pid": "42", "type": "category", "action": "block", "target": "porn", "tag": []string{"intf:synthetic-net"}, "notes": "original", "disabled": "1", "cronTime": "*/15 * * * *", "duration": "120", "expire": "7200", "useBf": true, "dnsmasq_only": true, "future": map[string]any{"secret": "SECRET"}}
}
func TestCategoryRuleMetadataNarrowPreservedAndStale(t *testing.T) {
	svc, _ := pairedMutateService(t)
	config := categoryConfigFixture()
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			if data["item"] != "policy" || data["value"].(map[string]any)["pid"] != "42" {
				t.Fatal("wrong getter")
			}
			return queueRuleFixture(config), nil
		}
		if data["item"] != "policy:update" {
			t.Fatal("wrong mutation")
		}
		value := data["value"].(map[string]any)
		if len(value) != 4 || value["pid"] != "42" {
			t.Fatal("not narrow")
		}
		for k, v := range value {
			if v == "" {
				delete(config, k)
			} else {
				config[k] = v
			}
		}
		config["updatedTime"] = 1700000000
		config["hitCount"] = "99"
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	before, err := svc.GetCategoryRuleConfig(context.Background(), "42")
	if err != nil || !before.Writable {
		t.Fatalf("view %+v %v", before, err)
	}
	raw, _ := json.Marshal(before)
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "future") {
		t.Fatal("raw leak")
	}
	note := "reviewed"
	patch := CategoryRuleConfigPatch{Revision: before.Revision, Notes: &note, Schedule: &QueueRuleSchedulePatch{CronTime: "0 9 * * 1-5", DurationSeconds: 3600}}
	result, err := svc.UpdateCategoryRuleConfig(context.Background(), "42", patch)
	if err != nil || !result.Changed || writes != 1 {
		t.Fatalf("update %+v %v", result, err)
	}
	if config["disabled"] != "1" || config["expire"] != "7200" || config["useBf"] != true || config["dnsmasq_only"] != true || config["future"].(map[string]any)["secret"] != "SECRET" {
		t.Fatal("unrelated change")
	}
	if _, err := svc.UpdateCategoryRuleConfig(context.Background(), "42", patch); !errors.Is(err, ErrCategoryRuleConflict) || writes != 1 {
		t.Fatal("stale wrote")
	}
}
func TestCategoryRuleMetadataReadonlyAndInvalid(t *testing.T) {
	for _, change := range []map[string]any{{"method": "auto"}, {"method": "unknown"}, {"purpose": "dap"}, {"purpose": "managed"}, {"action": "allow"}, {"tag": []string{"unsupported:1"}}, {"scope": "malformed"}, {"tag": []string{"tag:1", "tag:2"}}, {"targets": []string{"porn", "vpn"}}, {"guids": []string{"identity"}}, {"notes": "cannot be modified"}} {
		config := categoryConfigFixture()
		for k, v := range change {
			config[k] = v
		}
		state, err := parseCategoryRuleConfig(queueRuleFixture(config), "42")
		if err == nil && state.view.Writable {
			t.Fatalf("editable %v: %+v %v", change, state.view, err)
		}
	}
	svc, _ := pairedMutateService(t)
	writes := 0
	config := categoryConfigFixture()
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, _ map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			return queueRuleFixture(config), nil
		}
		writes++
		return nil, nil
	})
	before, _ := svc.GetCategoryRuleConfig(context.Background(), "42")
	for _, note := range []string{strings.Repeat("é", 101), "bad\rnote", "bad\x00note"} {
		if _, err := svc.UpdateCategoryRuleConfig(context.Background(), "42", CategoryRuleConfigPatch{Revision: before.Revision, Notes: &note}); !errors.Is(err, ErrCategoryRuleInvalid) {
			t.Fatal("invalid notes accepted")
		}
	}
	if _, err := svc.UpdateCategoryRuleConfig(context.Background(), "42", CategoryRuleConfigPatch{Revision: before.Revision, Schedule: &QueueRuleSchedulePatch{CronTime: "*/5 * * * *", DurationSeconds: 120}}); !errors.Is(err, ErrCategoryRuleInvalid) || writes != 0 {
		t.Fatal("invalid schedule wrote")
	}
}
func TestCategoryRuleMetadataRemoveNoopAndUncertain(t *testing.T) {
	svc, _ := pairedMutateService(t)
	config := categoryConfigFixture()
	writes := 0
	apply := true
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			return queueRuleFixture(config), nil
		}
		writes++
		if apply {
			for k, v := range data["value"].(map[string]any) {
				if v == "" {
					delete(config, k)
				} else {
					config[k] = v
				}
			}
		}
		return json.RawMessage(`{"code":200}`), nil
	})
	before, _ := svc.GetCategoryRuleConfig(context.Background(), "42")
	if _, err := svc.UpdateCategoryRuleConfig(context.Background(), "42", CategoryRuleConfigPatch{Revision: before.Revision}); err != nil || writes != 0 {
		t.Fatal("no-op wrote")
	}
	empty := ""
	result, err := svc.UpdateCategoryRuleConfig(context.Background(), "42", CategoryRuleConfigPatch{Revision: before.Revision, Notes: &empty, Schedule: &QueueRuleSchedulePatch{}})
	if err != nil || !result.Changed || writes != 1 {
		t.Fatalf("remove %v", err)
	}
	for _, k := range []string{"notes", "cronTime", "duration"} {
		if _, exists := config[k]; exists {
			t.Fatal("not removed")
		}
	}
	apply = false
	note := "new"
	if _, err := svc.UpdateCategoryRuleConfig(context.Background(), "42", CategoryRuleConfigPatch{Revision: result.View.Revision, Notes: &note}); !errors.Is(err, ErrCategoryRuleUncertain) || writes != 2 {
		t.Fatal("ack treated as confirmation")
	}
}

func TestCategoryRuleMetadataRejectsPairChangeAndUnrelatedReadbackChange(t *testing.T) {
	for _, pairChange := range []bool{false, true} {
		svc, _ := pairedMutateService(t)
		config := categoryConfigFixture()
		writes := 0
		svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
			if mtype == MTypeGet {
				return queueRuleFixture(config), nil
			}
			writes++
			for k, v := range data["value"].(map[string]any) {
				config[k] = v
			}
			if pairChange {
				svc.pairGeneration++
			} else {
				config["useBf"] = false
			}
			return json.RawMessage(`{"code":200}`), nil
		})
		before, err := svc.GetCategoryRuleConfig(context.Background(), "42")
		if err != nil {
			t.Fatal(err)
		}
		note := "changed"
		result, err := svc.UpdateCategoryRuleConfig(context.Background(), "42", CategoryRuleConfigPatch{Revision: before.Revision, Notes: &note})
		expected := ErrCategoryRuleUncertain
		if pairChange {
			expected = ErrNotPaired
		}
		if !errors.Is(err, expected) || result.Changed || writes != 1 {
			t.Fatalf("unverified result %+v %v writes%d", result, err, writes)
		}
	}
}

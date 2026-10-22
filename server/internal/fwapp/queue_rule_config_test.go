package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func queueRuleFixture(config map[string]any) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"code": 200, "data": config})
	return raw
}
func baseQueueRule() map[string]any {
	return map[string]any{"pid": "42", "action": "qos", "type": "dns", "target": "synthetic.invalid", "trafficDirection": "upload", "priority": 2, "qdisc": "fq_codel", "rateLimit": "12.5", "scope": []string{"AA:BB:CC:DD:EE:FF"}, "cronTime": "0 9 * * 1-5", "duration": "3600", "expire": "7200", "disabled": "1", "future": map[string]any{"secret": "SECRET"}, "hitCount": "8", "lastHitFlow": map[string]any{"secret": "FLOW_SECRET"}}
}
func TestQueueRuleConfigNarrowPatchPreservesReadback(t *testing.T) {
	svc, _ := pairedMutateService(t)
	config := baseQueueRule()
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if target != "0.0.0.0" {
			t.Fatal("wrong target")
		}
		if mtype == MTypeGet {
			if data["item"] != "policy" || data["value"].(map[string]any)["pid"] != "42" {
				t.Fatal("wrong getter")
			}
			return queueRuleFixture(config), nil
		}
		if mtype != MTypeCmd || data["item"] != "policy:update" {
			t.Fatal("wrong update")
		}
		value := data["value"].(map[string]any)
		if len(value) != 4 || value["pid"] != "42" || value["priority"] != 6 || value["rateLimit"] != float64(25) || value["qdisc"] != "cake" {
			t.Fatalf("non-narrow patch %+v", value)
		}
		for key, v := range value {
			config[key] = v
		}
		config["rateLimit"] = "25"
		config["updatedTime"] = 1700000000
		config["hitCount"] = "9"
		config["activatedTime"] = "1700000000"
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	before, err := svc.GetQueueRuleConfig(context.Background(), "42")
	if err != nil || !before.Writable {
		t.Fatalf("view %+v %v", before, err)
	}
	raw, _ := json.Marshal(before)
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "future") {
		t.Fatal("raw config leak")
	}
	priority := 6
	rate := 25.0
	discipline := "cake"
	result, err := svc.UpdateQueueRuleConfig(context.Background(), "42", QueueRuleConfigPatch{Revision: before.Revision, Priority: &priority, RateLimitMbps: &rate, Discipline: &discipline})
	if err != nil || !result.Changed || writes != 1 || *result.View.Rule.RateLimitMbps != 25 {
		t.Fatalf("result %+v writes %d err %v", result, writes, err)
	}
	if config["disabled"] != "1" || config["cronTime"] != "0 9 * * 1-5" || config["future"].(map[string]any)["secret"] != "SECRET" {
		t.Fatal("unrelated fields changed")
	}
	if _, err := svc.UpdateQueueRuleConfig(context.Background(), "42", QueueRuleConfigPatch{Revision: before.Revision, Priority: &priority}); !errors.Is(err, ErrQueueRuleConflict) || writes != 1 {
		t.Fatal("stale update wrote")
	}
	if _, err := svc.UpdateQueueRuleConfig(context.Background(), "42", QueueRuleConfigPatch{Revision: result.View.Revision, Priority: &priority}); err != nil || writes != 1 {
		t.Fatal("no-op wrote")
	}
}
func TestQueueRuleConfigRejectsInvalidReadonlyAndMismatch(t *testing.T) {
	svc, _ := pairedMutateService(t)
	config := baseQueueRule()
	writes := 0
	fail := false
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, _ map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			return queueRuleFixture(config), nil
		}
		writes++
		if fail {
			return nil, errors.New("SECRET transport")
		}
		return json.RawMessage(`{"code":200}`), nil
	})
	before, _ := svc.GetQueueRuleConfig(context.Background(), "42")
	priority := 3
	rate := 0.0
	disc := "netem"
	for _, patch := range []QueueRuleConfigPatch{{Revision: before.Revision, Priority: &priority}, {Revision: before.Revision, RateLimitMbps: &rate}, {Revision: before.Revision, Discipline: &disc}} {
		if _, err := svc.UpdateQueueRuleConfig(context.Background(), "42", patch); !errors.Is(err, ErrQueueRuleInvalid) || writes != 0 {
			t.Fatal("invalid patch wrote")
		}
	}
	config["qdisc"] = "netem"
	readonly, _ := svc.GetQueueRuleConfig(context.Background(), "42")
	priority = 4
	if readonly.Writable {
		t.Fatal("netem editable")
	}
	if _, err := svc.UpdateQueueRuleConfig(context.Background(), "42", QueueRuleConfigPatch{Revision: readonly.Revision, Priority: &priority}); !errors.Is(err, ErrQueueRuleReadOnly) || writes != 0 {
		t.Fatal("readonly wrote")
	}
	config["qdisc"] = "fq_codel"
	before, _ = svc.GetQueueRuleConfig(context.Background(), "42")
	if result, err := svc.UpdateQueueRuleConfig(context.Background(), "42", QueueRuleConfigPatch{Revision: before.Revision, Priority: &priority}); !errors.Is(err, ErrQueueRuleUncertain) || result.Changed || writes != 1 {
		t.Fatal("ack mistaken for confirmation")
	}
	fail = true
	if _, err := svc.UpdateQueueRuleConfig(context.Background(), "42", QueueRuleConfigPatch{Revision: before.Revision, Priority: &priority}); !errors.Is(err, ErrQueueRuleUncertain) || writes != 2 || strings.Contains(err.Error(), "SECRET") {
		t.Fatal("uncertain write retried or raw error exposed")
	}
}
func TestQueueRuleConfigRevisionIgnoresOnlyRuntimeFields(t *testing.T) {
	config := baseQueueRule()
	a, _ := parseQueueRuleConfig(queueRuleFixture(config), "42")
	config["hitCount"] = "900"
	config["lastHitFlow"] = map[string]any{"other": "SECRET"}
	config["lastHitTs"] = 123
	config["activatedTime"] = 345
	config["lastActivatedTime"] = 567
	config["updatedTime"] = 789
	b, _ := parseQueueRuleConfig(queueRuleFixture(config), "42")
	if a.view.Revision != b.view.Revision {
		t.Fatal("runtime churn changed draft revision")
	}
	config["scope"] = []string{"11:22:33:44:55:66"}
	c, _ := parseQueueRuleConfig(queueRuleFixture(config), "42")
	if b.view.Revision == c.view.Revision {
		t.Fatal("scope change missed")
	}
	config["future"] = "changed"
	d, _ := parseQueueRuleConfig(queueRuleFixture(config), "42")
	if c.view.Revision == d.view.Revision {
		t.Fatal("unknown config change missed")
	}
	config["action"] = "block"
	if _, err := parseQueueRuleConfig(queueRuleFixture(config), "42"); !errors.Is(err, ErrQueueRuleReadOnly) {
		t.Fatal("non-qos accepted")
	}
}

func TestQueueRuleScheduleSetRemoveAndPreservation(t *testing.T) {
	svc, _ := pairedMutateService(t)
	config := baseQueueRule()
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			return queueRuleFixture(config), nil
		}
		value := data["value"].(map[string]any)
		if data["item"] != "policy:update" || len(value) != 3 || value["pid"] != "42" {
			t.Fatal("schedule submitted unrelated fields")
		}
		for key, v := range value {
			if v == "" {
				delete(config, key)
			} else {
				config[key] = v
			}
		}
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	before, err := svc.GetQueueRuleConfig(context.Background(), "42")
	if err != nil {
		t.Fatal(err)
	}
	patch := QueueRuleConfigPatch{Revision: before.Revision, Schedule: &QueueRuleSchedulePatch{CronTime: "30 8 * * 1-5", DurationSeconds: 7200}}
	result, err := svc.UpdateQueueRuleConfig(context.Background(), "42", patch)
	if err != nil || !result.Changed || writes != 1 || result.View.Rule.CronTime != "30 8 * * 1-5" || *result.View.Rule.DurationSeconds != 7200 {
		t.Fatalf("set %+v %v", result, err)
	}
	if config["expire"] != "7200" || config["disabled"] != "1" || config["future"].(map[string]any)["secret"] != "SECRET" {
		t.Fatal("schedule changed unrelated config")
	}
	result, err = svc.UpdateQueueRuleConfig(context.Background(), "42", QueueRuleConfigPatch{Revision: result.View.Revision, Schedule: &QueueRuleSchedulePatch{}})
	if err != nil || !result.Changed || writes != 2 || result.View.Rule.CronTime != "" || result.View.Rule.DurationSeconds != nil {
		t.Fatalf("remove %+v %v", result, err)
	}
	if config["expire"] != "7200" || config["disabled"] != "1" {
		t.Fatal("remove changed expiry or pause")
	}
}
func TestQueueRuleScheduleValidation(t *testing.T) {
	for _, cron := range []string{"0 9 * * *", "30 23 * * 0,2,4-6"} {
		if !validQueueSchedule(QueueRuleSchedulePatch{CronTime: cron, DurationSeconds: 3600}) {
			t.Fatal("valid rejected", cron)
		}
	}
	for _, schedule := range []QueueRuleSchedulePatch{{CronTime: "0 24 * * *", DurationSeconds: 3600}, {CronTime: "0 9 * * 7", DurationSeconds: 3600}, {CronTime: "0 9 * * 5-1", DurationSeconds: 3600}, {CronTime: "0 9 * * *", DurationSeconds: 59}, {CronTime: "0 9 * * *", DurationSeconds: 604801}, {DurationSeconds: 3600}, {CronTime: "0 9 31 2 *", DurationSeconds: 3600}, {CronTime: "0 9 * * ", DurationSeconds: 3600}} {
		if validQueueSchedule(schedule) {
			t.Fatal("invalid accepted", schedule)
		}
	}
}

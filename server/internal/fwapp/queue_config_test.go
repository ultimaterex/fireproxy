package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func queueTestService(t *testing.T) (*Service, map[string]any, *int) {
	t.Helper()
	svc, _ := pairedMutateService(t)
	policy := map[string]any{"qos": map[string]any{"state": true, "mode": "adaptive", "qdisc": "fq_codel", "wanConfs": map[string]any{"wan": map[string]any{"upload": false}}, "future": "SECRET_QOS"}, "app": map[string]any{"bandwidth": map[string]any{"upload": 100, "download": 500, "wanConfs": map[string]any{"wan": map[string]any{"upload": 20, "download": 80}}, "future": "SECRET_BANDWIDTH"}, "family": map[string]any{"mode": "native", "private": "SECRET_APP"}}, "ssh": map[string]any{"password": "SECRET_SSH"}}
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
		for key, field := range value {
			if key != "qos" && key != "app" {
				t.Fatal("unrelated top-level write")
			}
			policy[key] = field
		}
		*writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	return svc, policy, writes
}
func TestQueueConfigPreservesUnknownFieldsAndWANOverrides(t *testing.T) {
	svc, policy, writes := queueTestService(t)
	view, err := svc.GetQueueConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	mode := "static"
	result, err := svc.UpdateQueueConfig(context.Background(), QueueConfigPatch{Revision: view.Revision, Mode: &mode})
	if err != nil || !result.Changed || *writes != 1 {
		t.Fatalf("result %+v err %v", result, err)
	}
	qos := policy["qos"].(map[string]any)
	if qos["future"] != "SECRET_QOS" || qos["wanConfs"] == nil || qos["state"] != true {
		t.Fatal("qos overrides lost")
	}
	up, down := 200, 700
	result, err = svc.UpdateQueueConfig(context.Background(), QueueConfigPatch{Revision: result.View.Revision, Upload: &up, Download: &down})
	if err != nil || !result.Changed || *writes != 2 {
		t.Fatalf("rate patch %v", err)
	}
	app := policy["app"].(map[string]any)
	bandwidth := app["bandwidth"].(map[string]any)
	if app["family"] == nil || bandwidth["wanConfs"] == nil || bandwidth["future"] != "SECRET_BANDWIDTH" || policy["ssh"] == nil {
		t.Fatal("unrelated app/bandwidth policy replaced")
	}
	encoded, _ := json.Marshal(result)
	if strings.Contains(string(encoded), "SECRET") {
		t.Fatal("opaque configuration leaked")
	}
	history, _ := json.Marshal(QueueConfigHistory(result.View.Queue, QueueConfigPatch{Upload: &up}))
	if strings.Contains(string(history), "wan") || strings.Contains(string(history), "SECRET") {
		t.Fatal("history exceeded reviewed scope")
	}
}
func TestQueueConflictValidationAndUncertainReadback(t *testing.T) {
	svc, policy, writes := queueTestService(t)
	view, _ := svc.GetQueueConfig(context.Background())
	mode := "static"
	policy["qos"].(map[string]any)["future"] = "CHANGED"
	if _, err := svc.UpdateQueueConfig(context.Background(), QueueConfigPatch{Revision: view.Revision, Mode: &mode}); !errors.Is(err, ErrQueueConflict) || *writes != 0 {
		t.Fatal("stale revision applied")
	}
	view, _ = svc.GetQueueConfig(context.Background())
	bad := 0
	if _, err := svc.UpdateQueueConfig(context.Background(), QueueConfigPatch{Revision: view.Revision, Upload: &bad}); !errors.Is(err, ErrQueueInvalid) || *writes != 0 {
		t.Fatal("zero rate applied")
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		*writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	result, err := svc.UpdateQueueConfig(context.Background(), QueueConfigPatch{Revision: view.Revision, Mode: &mode})
	if !errors.Is(err, ErrQueueUncertain) || result.Changed || *writes != 1 {
		t.Fatal("ack accepted without stored configuration readback")
	}
}
func TestQueueUnknownStateIsNotImplicitlyEnabled(t *testing.T) {
	svc, policy, writes := queueTestService(t)
	policy["qos"] = map[string]any{"future": "PRESERVE"}
	view, _ := svc.GetQueueConfig(context.Background())
	mode := "adaptive"
	if view.Queue.Enabled != nil {
		t.Fatal("missing state defaulted")
	}
	if _, err := svc.UpdateQueueConfig(context.Background(), QueueConfigPatch{Revision: view.Revision, Mode: &mode}); !errors.Is(err, ErrQueueInvalid) || *writes != 0 {
		t.Fatal("unknown state enabled implicitly")
	}
	off := false
	result, err := svc.UpdateQueueConfig(context.Background(), QueueConfigPatch{Revision: view.Revision, Mode: &mode, Enabled: &off})
	if err != nil || !result.Changed || result.View.Queue.Enabled == nil || *result.View.Queue.Enabled {
		t.Fatal("explicit disabled state not preserved")
	}
}

func TestQueueWANEditsPreserveOtherScopesAndUnknowns(t *testing.T) {
	svc, policy, writes := queueTestService(t)
	qos := policy["qos"].(map[string]any)
	qosWANs := qos["wanConfs"].(map[string]any)
	qosWANs["other"] = map[string]any{"upload": true, "future": "KEEP_OTHER"}
	qosWANs["wan"].(map[string]any)["future"] = "KEEP_WAN"
	view, err := svc.GetQueueConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !view.WANEditability["wan"].Policy || !view.WANEditability["wan"].Rates || view.WANEditability["other"].Rates {
		t.Fatal("editability does not match existing objects")
	}
	on, up := true, 30
	patch := QueueConfigPatch{Revision: view.Revision, WANs: []QueueWANPatch{{ID: "wan", UploadEnabled: &on, Upload: &up}}}
	result, err := svc.UpdateQueueConfig(context.Background(), patch)
	if err != nil || !result.Changed || *writes != 1 {
		t.Fatalf("patch: %v", err)
	}
	q := policy["qos"].(map[string]any)
	w := q["wanConfs"].(map[string]any)
	if q["mode"] != "adaptive" || w["other"].(map[string]any)["future"] != "KEEP_OTHER" || w["wan"].(map[string]any)["future"] != "KEEP_WAN" || w["wan"].(map[string]any)["upload"] != true {
		t.Fatal("policy scope lost")
	}
	bw := policy["app"].(map[string]any)["bandwidth"].(map[string]any)
	rate, _ := queueRate(bw["wanConfs"].(map[string]any)["wan"].(map[string]any)["upload"])
	if rate != 30 || bw["download"].(json.Number).String() != "500" {
		t.Fatal("wrong rate scope")
	}
	history, _ := json.Marshal(QueueConfigHistory(result.View.Queue, patch))
	if strings.Contains(string(history), "KEEP") || strings.Contains(string(history), `"id"`) || !strings.Contains(string(history), "upload_mbps") {
		t.Fatal("history scope")
	}
}
func TestQueueWANRejectsUnknownDuplicateAndMissingEntries(t *testing.T) {
	svc, _, writes := queueTestService(t)
	view, _ := svc.GetQueueConfig(context.Background())
	on, up, invalid := true, 30, 0
	tests := [][]QueueWANPatch{
		{{ID: "missing", Upload: &up}},
		{{ID: "wan", Upload: &up}, {ID: "wan", Upload: &up}},
		{{ID: "wan", Upload: &invalid}},
	}
	for _, changes := range tests {
		if _, err := svc.UpdateQueueConfig(context.Background(), QueueConfigPatch{Revision: view.Revision, WANs: changes}); !errors.Is(err, ErrQueueInvalid) {
			t.Fatalf("accepted %#v: %v", changes, err)
		}
	}
	// Existing rate-only WAN must not acquire a policy entry.
	svc2, policy, _ := queueTestService(t)
	delete(policy["qos"].(map[string]any)["wanConfs"].(map[string]any), "wan")
	v, _ := svc2.GetQueueConfig(context.Background())
	if _, err := svc2.UpdateQueueConfig(context.Background(), QueueConfigPatch{Revision: v.Revision, WANs: []QueueWANPatch{{ID: "wan", UploadEnabled: &on}}}); !errors.Is(err, ErrQueueInvalid) {
		t.Fatal("created missing policy entry")
	}
	if *writes != 0 {
		t.Fatal("invalid edit wrote")
	}
}

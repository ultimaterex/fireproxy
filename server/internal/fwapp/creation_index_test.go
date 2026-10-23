package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func indexedCreationService(t *testing.T, row map[string]any, afterCreate ...func(map[string]any)) (*Service, *int) {
	t.Helper()
	svc, root, _ := regionsTestService(t)
	root["policyRules"] = []any{}
	index := []any{row}
	writes := new(int)
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			if data["item"] == "policies" {
				return completeRuleFixture(t, index), nil
			}
			if data["item"] == "country:supported" {
				return json.RawMessage(`{"code":200,"data":{"supported":["US"]}}`), nil
			}
			t.Fatal("unexpected getter")
		}
		if mtype != MTypeCmd || data["item"] != "policy:create" {
			t.Fatal("unexpected mutation")
		}
		*writes++
		created := map[string]any{"pid": "100"}
		for k, v := range data["value"].(map[string]any) {
			created[k] = v
		}
		index = append(index, created)
		for _, hook := range afterCreate {
			hook(root)
		}
		return queueRuleFixture(created), nil
	})
	return svc, writes
}
func TestCreationIndexFindsPausedRulesHiddenFromInit(t *testing.T) {
	t.Run("region", func(t *testing.T) {
		svc, writes := indexedCreationService(t, map[string]any{"pid": "42", "action": "block", "type": "country", "target": "US", "disabled": "1", "tag": []string{"intf:lan-one"}})
		view, err := svc.GetRegions(context.Background())
		if err != nil || len(view.Rules) != 1 {
			t.Fatal("index rule missing", err)
		}
		result, err := svc.CreateRegionRule(context.Background(), CreateRegionRequest{Country: "US", Kind: "network", ID: "lan-one", Direction: "bidirection", Revision: view.Revision})
		if !errors.Is(err, ErrRegionExists) || result.Attempted || *writes != 0 {
			t.Fatal("hidden paused region reached create", err)
		}
	})
	t.Run("queue", func(t *testing.T) {
		svc, writes := indexedCreationService(t, map[string]any{"pid": "42", "action": "qos", "type": "dns", "target": "synthetic.invalid", "trafficDirection": "upload", "disabled": "1", "tag": []string{"intf:lan-one"}})
		view, err := svc.GetQueueCreation(context.Background())
		if err != nil || len(view.Rules) != 1 {
			t.Fatal("index rule missing", err)
		}
		result, err := svc.CreateQueueRule(context.Background(), queueCreationRequest(view))
		if !errors.Is(err, ErrQueueCreateExists) || result.Attempted || *writes != 0 {
			t.Fatal("hidden paused queue reached create", err)
		}
	})
	t.Run("dns", func(t *testing.T) {
		svc, writes := indexedCreationService(t, map[string]any{"pid": "42", "action": "resolve", "type": "dns", "target": "synthetic.invalid", "resolver": "192.0.2.1", "disabled": "1", "tag": []string{"intf:lan-one"}})
		view, err := svc.GetDNSCreation(context.Background())
		if err != nil || len(view.Rules) != 1 {
			t.Fatal("index rule missing", err)
		}
		result, err := svc.CreateDNSRecord(context.Background(), dnsCreationRequest(view))
		if !errors.Is(err, ErrDNSCreateExists) || result.Attempted || *writes != 0 {
			t.Fatal("hidden paused resolver reached create", err)
		}
	})
}
func TestUnreportedRecognizedSelectorDoesNotBlockOtherScope(t *testing.T) {
	scope := []string{"02:00:00:00:00:99"}
	t.Run("region", func(t *testing.T) {
		svc, writes := indexedCreationService(t, map[string]any{"pid": "42", "action": "block", "type": "country", "target": "US", "disabled": "1", "scope": scope})
		view, err := svc.GetRegions(context.Background())
		if err != nil || view.Rules[0].ScopeKnown || !view.Rules[0].SelectorKnown {
			t.Fatal("selector identity conflated with label availability", err)
		}
		result, err := svc.CreateRegionRule(context.Background(), CreateRegionRequest{Country: "US", Kind: "system", ID: "0.0.0.0", Direction: "bidirection", Revision: view.Revision})
		if err != nil || result.Rule == nil || *writes != 1 {
			t.Fatal("different scope incorrectly blocked", err)
		}
	})
	t.Run("queue", func(t *testing.T) {
		svc, writes := indexedCreationService(t, map[string]any{"pid": "42", "action": "qos", "type": "dns", "target": "synthetic.invalid", "trafficDirection": "upload", "disabled": "1", "scope": scope})
		view, _ := svc.GetQueueCreation(context.Background())
		result, err := svc.CreateQueueRule(context.Background(), queueCreationRequest(view))
		if err != nil || result.Rule == nil || *writes != 1 {
			t.Fatal("different scope incorrectly blocked", err)
		}
	})
	t.Run("dns", func(t *testing.T) {
		svc, writes := indexedCreationService(t, map[string]any{"pid": "42", "action": "address", "type": "dns", "target": "synthetic.invalid", "resolver": "192.0.2.1", "disabled": "1", "scope": scope})
		view, _ := svc.GetDNSCreation(context.Background())
		result, err := svc.CreateDNSRecord(context.Background(), dnsCreationRequest(view))
		if err != nil || result.Record == nil || *writes != 1 {
			t.Fatal("different scope incorrectly blocked", err)
		}
	})
}
func TestCreationSnapshotRejectsIncompleteIndex(t *testing.T) {
	svc, _, _ := regionsTestService(t)
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet && data["item"] == "policies" {
			return json.RawMessage(`{"code":200,"data":{"policies":[],"number":1}}`), nil
		}
		calls++
		t.Fatal("incomplete index proceeded to more operations")
		return nil, nil
	})
	if _, err := svc.GetRegions(context.Background()); !errors.Is(err, ErrPolicyInventoryUnavailable) {
		t.Fatal("region accepted partial index", err)
	}
	if _, err := svc.GetQueueCreation(context.Background()); !errors.Is(err, ErrPolicyInventoryUnavailable) {
		t.Fatal("queue accepted partial index", err)
	}
	if _, err := svc.GetDNSCreation(context.Background()); !errors.Is(err, ErrPolicyInventoryUnavailable) || calls != 0 {
		t.Fatal("DNS accepted partial index", err)
	}
}

func TestCreationDoesNotConfirmWhenSelectedScopeDisappears(t *testing.T) {
	initial := func() map[string]any {
		return map[string]any{"pid": "42", "action": "block", "type": "dns", "target": "unrelated.invalid"}
	}
	removeNetwork := func(root map[string]any) { root["networkProfiles"] = map[string]any{} }
	t.Run("region", func(t *testing.T) {
		svc, writes := indexedCreationService(t, initial(), removeNetwork)
		view, _ := svc.GetRegions(context.Background())
		result, err := svc.CreateRegionRule(context.Background(), CreateRegionRequest{Country: "US", Kind: "network", ID: "lan-one", Direction: "bidirection", Revision: view.Revision})
		if !errors.Is(err, ErrRegionUncertain) || !result.Attempted || *writes != 1 {
			t.Fatal("vanished region scope confirmed", err)
		}
	})
	t.Run("queue", func(t *testing.T) {
		svc, writes := indexedCreationService(t, initial(), removeNetwork)
		view, _ := svc.GetQueueCreation(context.Background())
		result, err := svc.CreateQueueRule(context.Background(), queueCreationRequest(view))
		if !errors.Is(err, ErrQueueCreateUncertain) || !result.Attempted || *writes != 1 {
			t.Fatal("vanished queue scope confirmed", err)
		}
	})
	t.Run("dns", func(t *testing.T) {
		svc, writes := indexedCreationService(t, initial(), removeNetwork)
		view, _ := svc.GetDNSCreation(context.Background())
		result, err := svc.CreateDNSRecord(context.Background(), dnsCreationRequest(view))
		if !errors.Is(err, ErrDNSCreateUncertain) || !result.Attempted || *writes != 1 {
			t.Fatal("vanished DNS scope confirmed", err)
		}
	})
}

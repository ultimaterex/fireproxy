package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func protectionScopeFixture(t *testing.T) (*Service, map[string]any, map[string]map[string]any, *int) {
	t.Helper()
	svc, _ := pairedMutateService(t)
	policies := map[string]map[string]any{
		"0.0.0.0":           {"adblock": true, "safeSearch": map[string]any{"state": true}},
		"02:00:00:00:00:01": {"adblock": false, "safeSearch": map[string]any{"state": nil, "future": map[string]any{"large": json.Number("9007199254740993"), "secret": "SECRET"}}, "ssh": "SECRET_UNRELATED"},
		"tag:7":             {"adblock": nil, "safeSearch": map[string]any{"state": false}},
		"network:lan-one":   {"safeSearch": map[string]any{}, "adblock": true},
	}
	root := map[string]any{"policy": policies["0.0.0.0"], "hosts": []any{map[string]any{"mac": "02:00:00:00:00:01", "name": "Synthetic client", "policy": policies["02:00:00:00:00:01"]}}, "tags": map[string]any{"7": map[string]any{"name": "Synthetic group", "policy": policies["tag:7"]}}, "networkProfiles": map[string]any{"lan-one": map[string]any{"name": "Synthetic LAN", "policy": policies["network:lan-one"]}}, "runtimeFeatures": map[string]any{"adblock": false, "safe_search": true}}
	writes := new(int)
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { raw, _ := json.Marshal(root); return raw, nil })
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype != MTypeSet || data["item"] != "policy" || policies[target] == nil {
			t.Fatal("wrong policy target or operation")
		}
		value := data["value"].(map[string]any)
		if len(value) != 1 {
			t.Fatal("unreviewed policy fields sent")
		}
		for key, setting := range value {
			if key != "adblock" && key != "safeSearch" {
				t.Fatal("wrong service")
			}
			policies[target][key] = setting
		}
		*writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	return svc, root, policies, writes
}
func lookupProtectionScope(t *testing.T, view ProtectionScopesView, kind, id string) ProtectionScope {
	t.Helper()
	for _, scope := range view.Scopes {
		if scope.Kind == kind && scope.ID == id {
			return scope
		}
	}
	t.Fatal("scope missing")
	return ProtectionScope{}
}
func TestProtectionScopesExplicitOverridesAndInventory(t *testing.T) {
	svc, _, _, _ := protectionScopeFixture(t)
	view, err := svc.GetProtectionScopes(context.Background(), "adblock")
	if err != nil || len(view.Scopes) != 4 || view.RuntimeEnabled == nil || *view.RuntimeEnabled {
		t.Fatal("runtime/inventory read", err)
	}
	for _, want := range []struct{ kind, id, state string }{{"system", "0.0.0.0", "on"}, {"device", "02:00:00:00:00:01", "inherit"}, {"tag", "7", "exclude"}, {"network", "lan-one", "on"}} {
		got := lookupProtectionScope(t, view, want.kind, want.id)
		if got.State != want.state || !got.Writable {
			t.Fatalf("scope %+v", got)
		}
	}
	search, _ := svc.GetProtectionScopes(context.Background(), "safe_search")
	if lookupProtectionScope(t, search, "device", "02:00:00:00:00:01").State != "exclude" || lookupProtectionScope(t, search, "network", "lan-one").State != "unset" {
		t.Fatal("search state conflation")
	}
	raw, _ := json.Marshal(search)
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "future") || strings.Contains(string(raw), "9007199") {
		t.Fatal("raw policy escaped")
	}
}
func TestProtectionScopesNarrowWritePreservesEveryOtherPolicy(t *testing.T) {
	for _, service := range []string{"adblock", "safe_search"} {
		for _, target := range []struct{ kind, id, wire, state string }{{"system", "0.0.0.0", "0.0.0.0", "off"}, {"device", "02:00:00:00:00:01", "02:00:00:00:00:01", "on"}, {"tag", "7", "tag:7", "on"}, {"network", "lan-one", "network:lan-one", "exclude"}} {
			t.Run(service+target.kind, func(t *testing.T) {
				svc, _, policies, writes := protectionScopeFixture(t)
				view, _ := svc.GetProtectionScopes(context.Background(), service)
				before := lookupProtectionScope(t, view, target.kind, target.id)
				patch := ProtectionScopePatch{Service: service, Kind: target.kind, ID: target.id, Revision: before.Revision, State: target.state}
				result, err := svc.UpdateProtectionScope(context.Background(), patch)
				if err != nil || !result.Changed || *writes != 1 || result.Scope.State != target.state {
					t.Fatalf("update %+v %v", result, err)
				}
				if policies["02:00:00:00:00:01"]["ssh"] != "SECRET_UNRELATED" {
					t.Fatal("unrelated policy lost")
				}
				config := policies["02:00:00:00:00:01"]["safeSearch"].(map[string]any)
				if config["future"].(map[string]any)["large"] != json.Number("9007199254740993") {
					t.Fatal("unknown Safe Search fields lost")
				}
				patch.Revision = result.Scope.Revision
				if next, err := svc.UpdateProtectionScope(context.Background(), patch); err != nil || next.Changed || *writes != 1 {
					t.Fatal("unchanged policy wrote")
				}
			})
		}
	}
}
func TestProtectionScopesUnknownMissingAndDuplicateInventory(t *testing.T) {
	for _, raw := range []string{`{}`, `{"policy":null,"hosts":[{"mac":"02:00:00:00:00:01"}]}`, `{"policy":{"adblock":{"unsupported":"SECRET"}}}`} {
		state, err := parseProtectionScopes([]byte(raw), "adblock")
		if err != nil {
			t.Fatal(err)
		}
		if state.view.Scopes[0].Writable {
			t.Fatal("unsupported/missing system policy editable")
		}
	}
	state, err := parseProtectionScopes([]byte(`{"policy":{},"hosts":[{"mac":"02:00:00:00:00:01","policy":{}}]}`), "safe_search")
	if err != nil || lookupProtectionScope(t, state.view, "device", "02:00:00:00:00:01").State != "unset" {
		t.Fatal("absent override became explicit inheritance")
	}
	_, err = parseProtectionScopes([]byte(`{"hosts":[{"mac":"02:00:00:00:00:01","policy":{}},{"mac":"02:00:00:00:00:01","policy":{}}]}`), "adblock")
	if !errors.Is(err, ErrProtectionScopesUnavailable) {
		t.Fatal("ambiguous scope allowed")
	}
}
func TestProtectionScopesConflictInvalidAndUncertainNeverRetry(t *testing.T) {
	svc, _, policies, writes := protectionScopeFixture(t)
	view, _ := svc.GetProtectionScopes(context.Background(), "safe_search")
	before := lookupProtectionScope(t, view, "device", "02:00:00:00:00:01")
	patch := ProtectionScopePatch{Service: "safe_search", Kind: "device", ID: before.ID, Revision: before.Revision, State: "on"}
	policies[before.ID]["safeSearch"].(map[string]any)["future"] = "CHANGED"
	if _, err := svc.UpdateProtectionScope(context.Background(), patch); !errors.Is(err, ErrProtectionScopeConflict) || *writes != 0 {
		t.Fatal("stale draft wrote")
	}
	for _, bad := range []ProtectionScopePatch{{Service: "family", Kind: "system", ID: "0.0.0.0", Revision: before.Revision, State: "on"}, {Service: "adblock", Kind: "system", ID: "0.0.0.0", Revision: before.Revision, State: "exclude"}, {Service: "adblock", Kind: "device", ID: "arbitrary", Revision: before.Revision, State: "on"}} {
		if _, err := svc.UpdateProtectionScope(context.Background(), bad); !errors.Is(err, ErrProtectionScopeInvalid) || *writes != 0 {
			t.Fatal("invalid scope wrote")
		}
	}
	view, _ = svc.GetProtectionScopes(context.Background(), "safe_search")
	patch.Revision = lookupProtectionScope(t, view, "device", before.ID).Revision
	for _, fail := range []bool{false, true} {
		svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
			*writes++
			if fail {
				return nil, errors.New("SECRET transport")
			}
			return json.RawMessage(`{"code":200}`), nil
		})
		count := *writes
		result, err := svc.UpdateProtectionScope(context.Background(), patch)
		if !errors.Is(err, ErrProtectionScopeUncertain) || result.Changed || *writes != count+1 || strings.Contains(err.Error(), "SECRET") {
			t.Fatal("uncertain outcome confirmed or retried")
		}
	}
}

func TestProtectionScopesBoundAndPairingGeneration(t *testing.T) {
	hosts := make([]map[string]any, 2050)
	for i := range hosts {
		hosts[i] = map[string]any{"mac": fmt.Sprintf("02:00:00:00:%02X:%02X", i/256, i%256), "policy": map[string]any{}}
	}
	raw, _ := json.Marshal(map[string]any{"policy": map[string]any{}, "hosts": hosts})
	state, err := parseProtectionScopes(raw, "adblock")
	if err != nil || len(state.view.Scopes) != 2048 || state.view.Omitted != 3 {
		t.Fatal("scope inventory bound failed")
	}
	svc, _, _, writes := protectionScopeFixture(t)
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		svc.mu.Lock()
		svc.pairGeneration++
		svc.mu.Unlock()
		return raw, nil
	})
	if _, err := svc.GetProtectionScopes(context.Background(), "adblock"); !errors.Is(err, ErrNotPaired) || *writes != 0 {
		t.Fatal("changed connector generation was accepted")
	}
}

func TestHostAdblockReadPreservesOverrideMeaning(t *testing.T) {
	for _, tc := range []struct{ raw, state string }{{`{"adblock":true}`, "on"}, {`{"adblock":false}`, "inherit"}, {`{"adblock":null}`, "exclude"}, {`{}`, "unset"}, {`null`, "unknown"}, {`{"adblock":{"unsupported":true}}`, "unknown"}} {
		hosts := parseHostPolicies([]rawHost{{MAC: "02:00:00:00:00:01", Policy: json.RawMessage(tc.raw)}}, nil)
		if len(hosts) != 1 || hosts[0].AdblockState != tc.state {
			t.Fatalf("host policy %s lost meaning: %+v", tc.raw, hosts)
		}
	}
}

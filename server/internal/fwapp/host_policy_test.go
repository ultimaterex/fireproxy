package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestHostPolicyFailedRefreshDoesNotOverlayRequestedState(t *testing.T) {
	svc, sent := pairedMutateService(t)
	initRaw, err := os.ReadFile(filepath.Join("testdata", "init_rules_min.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { return json.RawMessage(initRaw), nil })
	if _, err := svc.RefreshRules(context.Background()); err != nil {
		t.Fatal(err)
	}
	before, _ := svc.LookupHostPolicy("AA:BB:CC:DD:EE:01")
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		return nil, errors.New("synthetic refresh unavailable")
	})
	svc.SetSendFn(func(_ context.Context, _ Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
		if kind != MTypeSet {
			t.Fatalf("unexpected operation %s", kind)
		}
		*sent = append(*sent, sentCmd{item: data["item"].(string), data: data, target: target})
		return json.RawMessage(`{"code":200}`), nil
	})
	monitor, note := false, "Unconfirmed requested note"
	err = setHostPolicyTest(t, svc, "AA:BB:CC:DD:EE:01", HostPolicyPatch{Monitor: &monitor, Note: &note})
	if !errors.Is(err, ErrHostPolicyUnavailable) || len(*sent) != 0 {
		t.Fatalf("failure was confirmed or retried: %v sends %d", err, len(*sent))
	}
	after, _ := svc.LookupHostPolicy("AA:BB:CC:DD:EE:01")
	beforeJSON, _ := json.Marshal(before)
	afterJSON, _ := json.Marshal(after)
	if string(beforeJSON) != string(afterJSON) {
		t.Fatalf("uncertain requested state overlaid cache: before %s after %s", beforeJSON, afterJSON)
	}
}

func TestSetHostPolicyMonitorIsolation(t *testing.T) {
	svc, sent := pairedMutateService(t)
	initRaw, err := os.ReadFile(filepath.Join("testdata", "init_rules_min.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetFetchInit(func(ctx context.Context, creds Creds) (json.RawMessage, error) {
		return hostPolicyFixtureAfterWrites(t, initRaw, *sent), nil
	})
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype != MTypeSet {
			t.Fatalf("mtype %q", mtype)
		}
		*sent = append(*sent, sentCmd{item: data["item"].(string), data: data, target: target})
		return json.RawMessage(`{"code":200,"data":{"monitor":false}}`), nil
	})

	mon := false
	iso := true
	if err := setHostPolicyTest(t, svc, "aa-bb-cc-dd-ee-01", HostPolicyPatch{
		Monitor:   &mon,
		Isolation: &iso,
	}); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 {
		t.Fatalf("sent=%d", len(*sent))
	}
	got := (*sent)[0]
	if got.item != "policy" || got.target != "AA:BB:CC:DD:EE:01" {
		t.Fatalf("%+v", got)
	}
	val := got.data["value"].(map[string]any)
	if val["monitor"] != false {
		t.Fatalf("monitor %+v", val)
	}
	isoVal, _ := val["isolation"].(map[string]any)
	if isoVal["external"] != true {
		t.Fatalf("isolation %+v", val)
	}
}

func TestSetHostPolicyAdblockFamily(t *testing.T) {
	svc, sent := pairedMutateService(t)
	initRaw, err := os.ReadFile(filepath.Join("testdata", "init_rules_min.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetFetchInit(func(ctx context.Context, creds Creds) (json.RawMessage, error) {
		return hostPolicyFixtureAfterWrites(t, initRaw, *sent), nil
	})
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype != MTypeSet {
			t.Fatalf("mtype %q", mtype)
		}
		*sent = append(*sent, sentCmd{item: data["item"].(string), data: data, target: target})
		return json.RawMessage(`{"code":200}`), nil
	})

	adblock := true
	family := true
	if err := setHostPolicyTest(t, svc, "aa-bb-cc-dd-ee-01", HostPolicyPatch{
		Adblock: &adblock,
		Family:  &family,
	}); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 {
		t.Fatalf("sent=%d", len(*sent))
	}
	got := (*sent)[0]
	if got.item != "policy" || got.target != "AA:BB:CC:DD:EE:01" {
		t.Fatalf("%+v", got)
	}
	val := got.data["value"].(map[string]any)
	if val["adblock"] != true {
		t.Fatalf("adblock %+v", val)
	}
	if val["family"] != true {
		t.Fatalf("family %+v", val)
	}
	pol, ok := svc.LookupHostPolicy("AA:BB:CC:DD:EE:01")
	if !ok || !pol.Adblock || !pol.Family {
		t.Fatalf("overlay %+v", pol)
	}
}

func TestSetHostPolicyEmergencyNoteTags(t *testing.T) {
	svc, sent := pairedMutateService(t)
	initRaw, err := os.ReadFile(filepath.Join("testdata", "init_rules_min.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetFetchInit(func(ctx context.Context, creds Creds) (json.RawMessage, error) {
		return hostPolicyFixtureAfterWrites(t, initRaw, *sent), nil
	})
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		*sent = append(*sent, sentCmd{item: data["item"].(string), data: data, target: target})
		return json.RawMessage(`{"code":200}`), nil
	})
	on := true
	note := "tv night"
	tags := []string{"10"}
	if err := setHostPolicyTest(t, svc, "AA:BB:CC:DD:EE:01", HostPolicyPatch{
		Emergency: &on,
		Note:      &note,
		Tags:      &tags,
	}); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 {
		t.Fatalf("sent=%d", len(*sent))
	}
	val := (*sent)[0].data["value"].(map[string]any)
	if val["acl"] != false || val["_note"] != "tv night" {
		t.Fatalf("%+v", val)
	}
	if val["monitor"] != false {
		t.Fatalf("emergency should turn monitor off: %+v", val)
	}
	gotTags, _ := val["tags"].([]string)
	if len(gotTags) != 1 || gotTags[0] != "10" {
		t.Fatalf("tags %+v", val["tags"])
	}
	pol, ok := svc.LookupHostPolicy("AA:BB:CC:DD:EE:01")
	if !ok || !pol.Emergency || pol.Monitor {
		t.Fatalf("overlay %+v", pol)
	}
}

func TestSetHostPolicyEmergencyRejectsStaleInit(t *testing.T) {
	svc, sent := pairedMutateService(t)
	initRaw, err := os.ReadFile(filepath.Join("testdata", "init_rules_min.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetFetchInit(func(ctx context.Context, creds Creds) (json.RawMessage, error) {
		return json.RawMessage(initRaw), nil
	})
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		*sent = append(*sent, sentCmd{item: data["item"].(string), data: data, target: target})
		return json.RawMessage(`{"code":200}`), nil
	})
	if _, err := svc.RefreshRules(context.Background()); err != nil {
		t.Fatal(err)
	}
	before, ok := svc.LookupHostPolicy("AA:BB:CC:DD:EE:01")
	if !ok || before.Emergency || !before.Monitor {
		t.Fatalf("before %+v", before)
	}
	on := true
	if err := setHostPolicyTest(t, svc, "aa-bb-cc-dd-ee-01", HostPolicyPatch{
		Emergency: &on,
	}); !errors.Is(err, ErrHostPolicyUncertain) {
		t.Fatalf("stale init confirmed: %v", err)
	}
	if len(*sent) != 1 {
		t.Fatalf("sent=%d", len(*sent))
	}
	val := (*sent)[0].data["value"].(map[string]any)
	if val["acl"] != false || val["monitor"] != false {
		t.Fatalf("value %+v", val)
	}
	got, ok := svc.LookupHostPolicy("AA:BB:CC:DD:EE:01")
	if !ok || got.Emergency || !got.Monitor {
		t.Fatalf("requested state overlaid source: %+v", got)
	}
}

func TestSetHostPolicyMonitorClearsEmergency(t *testing.T) {
	svc, sent := pairedMutateService(t)
	initRaw, err := os.ReadFile(filepath.Join("testdata", "init_rules_min.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetFetchInit(func(ctx context.Context, creds Creds) (json.RawMessage, error) {
		return hostPolicyFixtureAfterWrites(t, initRaw, *sent), nil
	})
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		*sent = append(*sent, sentCmd{item: data["item"].(string), data: data, target: target})
		return json.RawMessage(`{"code":200}`), nil
	})
	if _, err := svc.RefreshRules(context.Background()); err != nil {
		t.Fatal(err)
	}
	on := true
	if err := setHostPolicyTest(t, svc, "AA:BB:CC:DD:EE:01", HostPolicyPatch{
		Emergency: &on,
	}); err != nil {
		t.Fatal(err)
	}
	got, ok := svc.LookupHostPolicy("AA:BB:CC:DD:EE:01")
	if !ok || !got.Emergency || got.Monitor {
		t.Fatalf("emergency on %+v", got)
	}
	mon := true
	if err := setHostPolicyTest(t, svc, "AA:BB:CC:DD:EE:01", HostPolicyPatch{
		Monitor: &mon,
	}); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 2 {
		t.Fatalf("sent=%d", len(*sent))
	}
	val := (*sent)[1].data["value"].(map[string]any)
	if val["monitor"] != true || val["acl"] != true {
		t.Fatalf("monitor on should clear emergency: %+v", val)
	}
	got, ok = svc.LookupHostPolicy("AA:BB:CC:DD:EE:01")
	if !ok || got.Emergency || !got.Monitor {
		t.Fatalf("monitor on %+v", got)
	}
}

func TestSetHostPolicyRequiresPatch(t *testing.T) {
	svc, _ := pairedMutateService(t)
	if err := setHostPolicyTest(t, svc, "AA:BB:CC:DD:EE:01", HostPolicyPatch{}); err == nil {
		t.Fatal("empty patch should fail")
	}
}

func TestSetEmergency(t *testing.T) {
	svc, sent := pairedMutateService(t)
	initRaw, err := os.ReadFile(filepath.Join("testdata", "init_rules_min.json"))
	if err != nil {
		t.Fatal(err)
	}
	svc.SetFetchInit(func(ctx context.Context, creds Creds) (json.RawMessage, error) {
		return json.RawMessage(initRaw), nil
	})
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype != MTypeCmd {
			t.Fatalf("mtype %q", mtype)
		}
		*sent = append(*sent, sentCmd{item: data["item"].(string), data: data, target: target})
		return json.RawMessage(`{"code":200}`), nil
	})
	if err := svc.SetEmergency(context.Background(), true, 30); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 || (*sent)[0].item != "policy:setDisableAll" {
		t.Fatalf("%+v", *sent)
	}
	val := (*sent)[0].data["value"].(map[string]any)
	if val["flag"] != "on" || val["expireMinute"] != 30 {
		t.Fatalf("%+v", val)
	}
	if err := svc.SetEmergency(context.Background(), false, 0); err != nil {
		t.Fatal(err)
	}
	val = (*sent)[1].data["value"].(map[string]any)
	if val["flag"] != "off" {
		t.Fatalf("%+v", val)
	}
}

// Captured host policies use booleans; upstream also accepts null for exclusion.
// The boolean API reports only whether a device override is explicitly enabled.
func TestHostProtectionOverrideReadStates(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		enabled   bool
	}{
		{"enabled", `{"adblock":true,"family":true,"monitor":false}`, true},
		{"inherit", `{"adblock":false,"family":false,"monitor":false}`, false},
		{"excluded", `{"adblock":null,"family":null,"monitor":false}`, false},
		{"absent", `{"monitor":false}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hp := HostPolicy{Monitor: true}
			applyRawHostPolicy(&hp, json.RawMessage(tc.raw))
			if hp.Adblock != tc.enabled || hp.Family != tc.enabled || hp.Monitor {
				t.Fatalf("unexpected policy: %+v", hp)
			}
		})
	}
}

// Fake box applies writes to its source response; a send acknowledgement alone
// deliberately does not supply any state to production confirmation.
func hostPolicyFixtureAfterWrites(t *testing.T, raw []byte, sent []sentCmd) json.RawMessage {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range sent {
		if cmd.item != "policy" {
			continue
		}
		for _, row := range root["hosts"].([]any) {
			host := row.(map[string]any)
			if NormalizeMAC(host["mac"].(string)) != cmd.target {
				continue
			}
			policy, _ := host["policy"].(map[string]any)
			if policy == nil {
				policy = map[string]any{}
				host["policy"] = policy
			}
			for key, value := range cmd.data["value"].(map[string]any) {
				policy[key] = value
			}
		}
	}
	out, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestHostPolicyReadbackRequiresExplicitMatchingFields(t *testing.T) {
	for _, tc := range []struct {
		name, policy string
		patch        HostPolicyPatch
		confirmed    bool
	}{
		{"missing monitor", `{}`, HostPolicyPatch{Monitor: hostPolicyBoolPtr(false)}, false},
		{"null monitor", `{"monitor":null}`, HostPolicyPatch{Monitor: hostPolicyBoolPtr(false)}, false},
		{"wrong monitor type", `{"monitor":"false"}`, HostPolicyPatch{Monitor: hostPolicyBoolPtr(false)}, false},
		{"missing implied acl", `{"monitor":true}`, HostPolicyPatch{Monitor: hostPolicyBoolPtr(true)}, false},
		{"confirmed monitor and acl", `{"monitor":true,"acl":true}`, HostPolicyPatch{Monitor: hostPolicyBoolPtr(true)}, true},
		{"missing isolation external", `{"isolation":{"internal":true}}`, HostPolicyPatch{Isolation: hostPolicyBoolPtr(false)}, false},
		{"explicit isolation false", `{"isolation":{"external":false}}`, HostPolicyPatch{Isolation: hostPolicyBoolPtr(false)}, true},
		{"null isolation external", `{"isolation":{"external":null}}`, HostPolicyPatch{Isolation: hostPolicyBoolPtr(false)}, false},
		{"wrong family type", `{"family":"true"}`, HostPolicyPatch{Family: hostPolicyBoolPtr(true)}, false},
		{"missing adblock", `{}`, HostPolicyPatch{Adblock: hostPolicyBoolPtr(false)}, false},
		{"matching adblock", `{"adblock":false}`, HostPolicyPatch{Adblock: hostPolicyBoolPtr(false)}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := pairedMutateService(t)
			writes := 0
			svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
				policy := tc.policy
				if writes == 0 {
					policy = `{"monitor":false,"acl":true,"isolation":{"external":false},"adblock":false,"family":false}`
				}
				return json.RawMessage(`{"hosts":[{"mac":"02:00:00:00:00:01","policy":` + policy + `}]}`), nil
			})
			svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
				writes++
				return json.RawMessage(`{"code":200}`), nil
			})
			err := setHostPolicyTest(t, svc, "02:00:00:00:00:01", tc.patch)
			if (err == nil) != tc.confirmed || (!tc.confirmed && !errors.Is(err, ErrHostPolicyUncertain)) || writes != 1 {
				t.Fatalf("confirmed=%v err=%v writes=%d", tc.confirmed, err, writes)
			}
		})
	}
}

func TestHostPolicyReportedFactsAreClonedAndNotSerialized(t *testing.T) {
	snap, err := ParseInitRules([]byte(`{"hosts":[{"mac":"02:00:00:00:00:01","policy":{"isolation":{"external":true},"tags":["10"]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	var cache RulesCache
	cache.Set(snap, time.Now())
	a, _, _ := cache.Get()
	a.Hosts[0].reported["isolation"].(map[string]any)["external"] = false
	a.Hosts[0].reported["tags"].([]any)[0] = "changed"
	b, _, _ := cache.Get()
	if b.Hosts[0].reported["isolation"].(map[string]any)["external"] != true || b.Hosts[0].reported["tags"].([]any)[0] != "10" {
		t.Fatal("verification cache aliased")
	}
	raw, _ := json.Marshal(b)
	if strings.Contains(string(raw), "reported") || strings.Contains(string(raw), "external") {
		t.Fatalf("internal evidence serialized: %s", raw)
	}
}

func hostPolicyBoolPtr(v bool) *bool { return &v }

func TestHostPolicyPairChangeCannotConfirmOrOverlay(t *testing.T) {
	svc, _ := pairedMutateService(t)
	writes := 0
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		svc.mu.Lock()
		svc.pairGeneration++
		svc.mu.Unlock()
		return json.RawMessage(`{"hosts":[{"mac":"02:00:00:00:00:01","policy":{"monitor":false}}]}`), nil
	})
	err := svc.SetHostPolicy(context.Background(), "02:00:00:00:00:01", HostPolicyPatch{Baseline: &HostPolicy{MAC: "02:00:00:00:00:01", Monitor: true, Known: map[string]bool{"monitor": true}}, Monitor: hostPolicyBoolPtr(false)})
	if !errors.Is(err, ErrHostPolicyUnavailable) || writes != 0 {
		t.Fatalf("err=%v writes=%d", err, writes)
	}
	if _, _, ok := svc.rules.Get(); ok {
		t.Fatal("old pairing source committed")
	}
	svc.mu.Lock()
	generation := svc.pairGeneration
	svc.mu.Unlock()
	_, err = svc.sendSet(context.Background(), generation-1, "02:00:00:00:00:01", map[string]any{"item": "policy"})
	if !errors.Is(err, ErrNotPaired) || writes != 0 {
		t.Fatalf("stale pairing sent: %v writes %d", err, writes)
	}
}

func TestHostPolicyKnownFieldsDoNotInferMissingOrMalformedValues(t *testing.T) {
	for _, tc := range []struct {
		name, policy string
		known        []string
	}{
		{"missing", `{}`, nil}, {"null", `null`, nil},
		{"explicit false", `{"monitor":false,"acl":false,"adblock":false,"family":false,"isolation":{"external":false},"_note":"","tags":[]}`, []string{"monitor", "emergency", "adblock", "family", "isolation", "note", "tags"}},
		{"malformed independent", `{"monitor":true,"family":"false","isolation":{"internal":true},"tags":[null],"_note":false}`, []string{"monitor"}},
		{"null fields", `{"monitor":null,"acl":null,"adblock":null,"family":null,"isolation":{"external":null},"_note":null,"tags":null}`, nil},
		{"numeric tag ids", `{"tags":[10,"20"]}`, []string{"tags"}},
		{"object adblock", `{"adblock":{"state":true}}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap, err := ParseInitRules([]byte(`{"hosts":[{"mac":"02:00:00:00:00:01","policy":` + tc.policy + `}]}`))
			if err != nil {
				t.Fatal(err)
			}
			hp := snap.Hosts[0]
			want := map[string]bool{}
			for _, field := range tc.known {
				want[field] = true
			}
			if !reflect.DeepEqual(hp.Known, want) {
				t.Fatalf("known=%v want=%v", hp.Known, want)
			}
			if tc.name == "explicit false" && (hp.Monitor || hp.Isolated || hp.Adblock || hp.Family || !hp.Emergency || hp.Note != "" || len(hp.Tags) != 0) {
				t.Fatalf("values=%+v", hp)
			}
			if tc.name == "malformed independent" && !hp.Monitor {
				t.Fatal("malformed family erased reported monitor")
			}
			var cache RulesCache
			cache.Set(snap, time.Now())
			a, _, _ := cache.Get()
			a.Hosts[0].Known["injected"] = true
			b, _, _ := cache.Get()
			if b.Hosts[0].Known["injected"] {
				t.Fatal("known fields aliased")
			}
		})
	}
}

func setHostPolicyTest(t *testing.T, svc *Service, mac string, patch HostPolicyPatch) error {
	t.Helper()
	if patch.empty() {
		return svc.SetHostPolicy(context.Background(), mac, patch)
	}
	if _, _, ok := svc.rules.Get(); !ok {
		if _, err := svc.RefreshRules(context.Background()); err != nil {
			return err
		}
	}
	baseline, _ := svc.LookupHostPolicy(mac)
	patch.Baseline = &baseline
	return svc.SetHostPolicy(context.Background(), mac, patch)
}

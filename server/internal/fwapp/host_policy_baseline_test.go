package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestHostPolicyPreflightComparesOnlyChangedFieldsAndCoupledEffects(t *testing.T) {
	const mac = "02:00:00:00:00:01"
	const original = `{"monitor":true,"acl":true,"adblock":false,"family":true,"tags":["10"],"_note":"Original"}`
	tags := []string{"30"}
	note := "Draft"
	for _, tc := range []struct {
		name, before, current string
		patch                 HostPolicyPatch
		conflict              bool
	}{
		{"changed monitor", original, `{"monitor":false,"acl":true}`, HostPolicyPatch{Monitor: hostPolicyBoolPtr(false)}, true},
		{"changed note", original, `{"_note":"Changed elsewhere"}`, HostPolicyPatch{Note: &note}, true},
		{"changed tags", original, `{"tags":["10","20"]}`, HostPolicyPatch{Tags: &tags}, true},
		{"unknown current monitor", original, `{"acl":true}`, HostPolicyPatch{Monitor: hostPolicyBoolPtr(false)}, true},
		{"unknown displayed monitor", `{}`, `{"monitor":false}`, HostPolicyPatch{Monitor: hostPolicyBoolPtr(false)}, true},
		{"implied acl changed", `{"monitor":false,"acl":true}`, `{"monitor":false,"acl":false}`, HostPolicyPatch{Monitor: hostPolicyBoolPtr(true)}, true},
		{"implied monitor changed", `{"monitor":false,"acl":true}`, `{"monitor":true,"acl":true}`, HostPolicyPatch{Emergency: hostPolicyBoolPtr(true)}, true},
		{"unrelated family change", original, `{"monitor":true,"acl":true,"family":false}`, HostPolicyPatch{Monitor: hostPolicyBoolPtr(false)}, false},
		{"tag reorder only", `{"tags":["10","20"]}`, `{"tags":["20","10"]}`, HostPolicyPatch{Tags: &tags}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := func(policy string) json.RawMessage {
				return json.RawMessage(`{"hosts":[{"mac":"` + mac + `","policy":` + policy + `}]}`)
			}
			baseline, err := ParseInitRules(raw(tc.before))
			if err != nil {
				t.Fatal(err)
			}
			tc.patch.Baseline = &baseline.Hosts[0]
			svc, sent := pairedMutateService(t)
			reads := 0
			svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
				reads++
				return hostPolicyFixtureAfterWrites(t, raw(tc.current), *sent), nil
			})
			svc.SetSendFn(func(_ context.Context, _ Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
				if kind != MTypeSet || data["item"] != "policy" || target != mac {
					t.Fatal("unexpected operation")
				}
				if _, ok := data["value"].(map[string]any)["baseline"]; ok {
					t.Fatal("baseline forwarded upstream")
				}
				*sent = append(*sent, sentCmd{item: "policy", data: data, target: target})
				return json.RawMessage(`{"code":200}`), nil
			})
			err = svc.SetHostPolicy(context.Background(), mac, tc.patch)
			if tc.conflict {
				if !errors.Is(err, ErrHostPolicyConflict) || len(*sent) != 0 || reads != 1 {
					t.Fatalf("conflict=%v writes=%d reads=%d", err, len(*sent), reads)
				}
			} else if err != nil || len(*sent) != 1 || reads != 2 {
				t.Fatalf("success=%v writes=%d reads=%d", err, len(*sent), reads)
			}
		})
	}
}

func TestHostPolicyMissingOrWrongBaselineCannotReadOrSubmit(t *testing.T) {
	svc, _ := pairedMutateService(t)
	calls := 0
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		calls++
		return nil, errors.New("unexpected read")
	})
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		calls++
		return nil, errors.New("unexpected send")
	})
	for _, base := range []*HostPolicy{nil, {MAC: "02:00:00:00:00:02"}, {MAC: "invalid"}} {
		err := svc.SetHostPolicy(context.Background(), "02:00:00:00:00:01", HostPolicyPatch{Baseline: base, Family: hostPolicyBoolPtr(false)})
		if err == nil || calls != 0 {
			t.Fatalf("err=%v calls=%d", err, calls)
		}
	}
}

type hostPolicyCacheRaceStore struct {
	Store
	onRules func()
}

func TestHostPolicyReadReturnsOwnResponseAfterCacheReplacement(t *testing.T) {
	const mac = "02:00:00:00:00:01"
	svc, _ := pairedMutateService(t)
	stale := HostPolicy{MAC: mac, Monitor: false, Known: map[string]bool{"monitor": true}}
	svc.vault.Store = &hostPolicyCacheRaceStore{Store: svc.vault.Store, onRules: func() { svc.rules.Set(RulesSnapshot{Hosts: []HostPolicy{stale}}, time.Now()) }}
	reads := 0
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		reads++
		return json.RawMessage(`{"hosts":[{"mac":"` + mac + `","policy":{"monitor":true}}]}`), nil
	})
	got, err := svc.ReadHostPolicy(context.Background(), mac, true)
	if err != nil || !got.Monitor || reads != 1 {
		t.Fatalf("fresh response replaced: %+v err=%v reads=%d", got, err, reads)
	}
	got, err = svc.ReadHostPolicy(context.Background(), mac, false)
	if err != nil || got.Monitor || reads != 1 {
		t.Fatalf("cached observation mismatch: %+v err=%v reads=%d", got, err, reads)
	}
	if _, err := svc.ReadHostPolicy(context.Background(), "invalid", true); err == nil || reads != 1 {
		t.Fatalf("invalid identity fetched source: err=%v reads=%d", err, reads)
	}
}

func TestHostPolicyUpdateReturnsOwnConfirmationAfterCacheReplacement(t *testing.T) {
	const mac = "02:00:00:00:00:01"
	svc, sent := pairedMutateService(t)
	svc.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, target string) (json.RawMessage, error) {
		*sent = append(*sent, sentCmd{item: "policy", data: data, target: target})
		return json.RawMessage(`{"code":200}`), nil
	})
	baseline := HostPolicy{MAC: mac, Monitor: true, Known: map[string]bool{"monitor": true}}
	svc.vault.Store = &hostPolicyCacheRaceStore{Store: svc.vault.Store, onRules: func() { svc.rules.Set(RulesSnapshot{Hosts: []HostPolicy{baseline}}, time.Now()) }}
	reads := 0
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		reads++
		return hostPolicyFixtureAfterWrites(t, json.RawMessage(`{"hosts":[{"mac":"`+mac+`","policy":{"monitor":true}}]}`), *sent), nil
	})
	got, err := svc.UpdateHostPolicy(context.Background(), mac, HostPolicyPatch{Baseline: &baseline, Monitor: hostPolicyBoolPtr(false)})
	if err != nil || got.Monitor || reads != 2 || len(*sent) != 1 {
		t.Fatalf("confirmation replaced: %+v err=%v reads=%d writes=%d", got, err, reads, len(*sent))
	}
	cached, _ := svc.LookupHostPolicy(mac)
	if !cached.Monitor {
		t.Fatal("test did not replace cache")
	}
}

func (s *hostPolicyCacheRaceStore) PutKV(key string, value []byte) error {
	err := s.Store.PutKV(key, value)
	if key == kvRulesCache {
		s.onRules()
	}
	return err
}
func TestHostPolicyPreflightUsesOwnFetchRatherThanOverwrittenCache(t *testing.T) {
	const mac = "02:00:00:00:00:01"
	svc, _ := pairedMutateService(t)
	writes := 0
	baseline := HostPolicy{MAC: mac, Monitor: false, Known: map[string]bool{"monitor": true}}
	// Deterministically model another init result replacing the cache after this
	// request has parsed and cached its own response, before it returns.
	svc.vault.Store = &hostPolicyCacheRaceStore{Store: svc.vault.Store, onRules: func() { svc.rules.Set(RulesSnapshot{Hosts: []HostPolicy{baseline}}, time.Now()) }}
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		return json.RawMessage(`{"hosts":[{"mac":"` + mac + `","policy":{"monitor":true}}]}`), nil
	})
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	snap, err := svc.RefreshRules(context.Background())
	if err != nil || len(snap.Hosts) != 1 || !snap.Hosts[0].Monitor {
		t.Fatalf("fresh result was replaced by cache: %+v %v", snap.Hosts, err)
	}
	err = svc.SetHostPolicy(context.Background(), mac, HostPolicyPatch{Baseline: &baseline, Monitor: hostPolicyBoolPtr(false)})
	if !errors.Is(err, ErrHostPolicyConflict) || writes != 0 {
		t.Fatalf("stale cache confirmed preflight: %v writes %d", err, writes)
	}
}

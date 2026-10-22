package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func resolverFixture(selected []string) json.RawMessage {
	data, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"selectedServers": selected, "allServers": []string{"cloudflare", "google", "https://TOKEN@hidden.invalid/dns-query"}, "customizedServers": []any{map[string]any{"stamp": "SECRET"}}, "killSwitch": true}})
	return data
}
func TestDoHResolversAllowlistPreserveAndReadback(t *testing.T) {
	svc, _ := pairedMutateService(t)
	selected := []string{"cloudflare", "https://TOKEN@custom.invalid/dns-query"}
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if data["item"] != "dohConfig" || target != "0.0.0.0" {
			t.Fatal("unrelated operation")
		}
		if mtype == MTypeGet {
			return resolverFixture(selected), nil
		}
		if mtype != MTypeSet {
			t.Fatal("unexpected operation")
		}
		value := data["value"].(map[string]any)
		if len(value) != 1 {
			t.Fatal("unrelated setting replaced")
		}
		selected = append([]string{}, value["servers"].([]string)...)
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	before, err := svc.GetDoHResolvers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if before.PreservedSelected != 1 || len(before.Candidates) != 2 {
		t.Fatalf("view %+v", before)
	}
	encoded, _ := json.Marshal(before)
	if strings.Contains(string(encoded), "TOKEN") || strings.Contains(string(encoded), "SECRET") {
		t.Fatal("sensitive resolver material exposed")
	}
	result, err := svc.UpdateDoHResolvers(context.Background(), DoHResolverPatch{Revision: before.Revision, Add: []string{"google"}, Remove: []string{"cloudflare"}})
	if err != nil || !result.Changed || writes != 1 || len(selected) != 2 || selected[0] != "https://TOKEN@custom.invalid/dns-query" || selected[1] != "google" {
		t.Fatalf("result %+v writes %d err %v", result, writes, err)
	}
	history, _ := json.Marshal(DoHResolverHistory(result.View))
	if strings.Contains(string(history), "TOKEN") {
		t.Fatal("hidden selection in history")
	}
	if _, err := svc.UpdateDoHResolvers(context.Background(), DoHResolverPatch{Revision: before.Revision, Add: []string{"cloudflare"}}); !errors.Is(err, ErrDoHResolverConflict) || writes != 1 {
		t.Fatal("stale draft wrote")
	}
	if _, err := svc.UpdateDoHResolvers(context.Background(), DoHResolverPatch{Revision: result.View.Revision}); err != nil || writes != 1 {
		t.Fatal("no-op wrote")
	}
}

func TestDoHResolverUncertaintyAndEmptyDoNotRetry(t *testing.T) {
	svc, _ := pairedMutateService(t)
	selected := []string{"cloudflare"}
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, _ map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			return resolverFixture(selected), nil
		}
		writes++
		return nil, errors.New("SECRET uncertain transport")
	})
	before, _ := svc.GetDoHResolvers(context.Background())
	if _, err := svc.UpdateDoHResolvers(context.Background(), DoHResolverPatch{Revision: before.Revision, Remove: []string{"cloudflare"}}); !errors.Is(err, ErrDoHResolverEmpty) || writes != 0 {
		t.Fatal("empty fallback selection sent")
	}
	if _, err := svc.UpdateDoHResolvers(context.Background(), DoHResolverPatch{Revision: before.Revision, Add: []string{"https://TOKEN@hidden.invalid/dns-query"}}); !errors.Is(err, ErrDoHResolverInvalid) || writes != 0 {
		t.Fatal("hidden label edited")
	}
	if _, err := svc.UpdateDoHResolvers(context.Background(), DoHResolverPatch{Revision: before.Revision, Add: []string{"google"}}); !errors.Is(err, ErrDoHResolverUncertain) || writes != 1 {
		t.Fatal("uncertain write retried or confirmed")
	}
}

func TestDoHResolverAcknowledgementRequiresReadback(t *testing.T) {
	svc, _ := pairedMutateService(t)
	writes := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, _ map[string]any, _ string) (json.RawMessage, error) {
		if mtype == MTypeGet {
			return resolverFixture([]string{"cloudflare"}), nil
		}
		writes++
		return json.RawMessage(`{"code":200}`), nil
	})
	before, _ := svc.GetDoHResolvers(context.Background())
	result, err := svc.UpdateDoHResolvers(context.Background(), DoHResolverPatch{Revision: before.Revision, Add: []string{"google"}})
	if !errors.Is(err, ErrDoHResolverUncertain) || result.Changed || writes != 1 {
		t.Fatal("acknowledgement treated as confirmed config")
	}
}

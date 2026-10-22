package fwapp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestAccessMembersCoverageAndAllowlist(t *testing.T) {
	for _, raw := range []string{"", "null", `{}`, `"bad"`} {
		if got := parseAccessMembers(json.RawMessage(raw)); got != nil {
			t.Fatalf("unavailable %s: %+v", raw, got)
		}
	}
	if got := parseAccessMembers(json.RawMessage(`[]`)); got == nil || got.Clients == nil || len(got.Clients) != 0 {
		t.Fatal("explicit empty lost")
	}
	raw := `{"eMembers":[{"eid":"e1","dName":"Phone","name":"synthetic@example.test","lastVisit":"1700000000","lastPairTs":1690000000,"key":"SECRET"},{"eid":"e1"},{"dName":"Missing ID"},{"eid":"e2","lastVisit":1700000000000}]}`
	snap, err := ParseInitObservatory([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	got := snap.Access
	if got == nil || len(got.Clients) != 2 || got.Omitted != 2 || got.Clients[0].LastVisit != 1700000000 || got.Clients[1].LastVisit != 0 {
		t.Fatalf("coverage %+v", got)
	}
	encoded, _ := json.Marshal(got)
	if strings.Contains(string(encoded), "SECRET") {
		t.Fatal("unallowlisted field exposed")
	}
}

func TestAccessSelfUsesEIDAndClonesCache(t *testing.T) {
	svc, _ := pairedMutateService(t)
	svc.obsCache.Set(ObservatorySnapshot{Access: &AccessInventory{Clients: []AccessClient{{ID: "e2", Name: "FireProxy"}, {ID: "e1", Name: "Phone"}}}}, time.Now())
	view, err := svc.ListAccess(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if view.Inventory.Clients[0].Self || !view.Inventory.Clients[1].Self {
		t.Fatal("self must use endpoint ID")
	}
	view.Inventory.Clients[1].Name = "Changed"
	cached, _, _ := svc.obsCache.Get()
	if cached.Access.Clients[1].Self || cached.Access.Clients[1].Name != "Phone" {
		t.Fatal("response mutated cache")
	}
	if err := svc.Unpair(); err != nil {
		t.Fatal(err)
	}
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		t.Fatal("unpaired read contacted router")
		return nil, nil
	})
	view, err = svc.ListAccess(context.Background())
	if err != nil || view.Inventory != nil || view.Status.Paired {
		t.Fatal("unpaired inventory exposed")
	}
}

package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestRemoteNeighborsSourceAndPrivacy(t *testing.T) {
	svc, _ := pairedMutateService(t)
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if mtype != MTypeGet || data["item"] != "neighbors" || target != "02:00:00:00:00:01" {
			t.Fatal("unexpected request")
		}
		return json.RawMessage(`{"code":200,"data":{"192.0.2.1":{"count":2,"ob":0,"rb":12,"name":"SECRET","dp":[42]},"bad":{"count":1}}}`), nil
	})
	got, err := svc.GetDeviceRemoteNeighbors(context.Background(), "02:00:00:00:00:01")
	if err != nil || len(got.Neighbors) != 1 || got.Omitted != 1 || got.Neighbors[0].SentBytes == nil || *got.Neighbors[0].SentBytes != 0 {
		t.Fatal(got, err)
	}
	b, _ := json.Marshal(got)
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), `"dp"`) {
		t.Fatal("extra fields exposed")
	}
	if _, err = svc.GetDeviceRemoteNeighbors(context.Background(), "invalid"); err == nil || calls != 1 {
		t.Fatal("invalid target reached source")
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		svc.Unpair()
		return json.RawMessage(`{"code":200,"data":{}}`), nil
	})
	if _, err = svc.GetDeviceRemoteNeighbors(context.Background(), "02:00:00:00:00:01"); err == nil {
		t.Fatal("stale pairing accepted")
	}
}

func TestRemoteNeighborsBoundAndMalformed(t *testing.T) {
	rows := map[string]any{}
	for i := 0; i < 101; i++ {
		rows[fmt.Sprintf("192.0.2.%d", i+1)] = map[string]any{"count": i}
	}
	rows["not-an-address"] = map[string]any{}
	raw, _ := json.Marshal(rows)
	got, err := parseDeviceRemoteNeighbors(raw)
	if err != nil || len(got.Neighbors) != 100 || got.Omitted != 2 || got.SourceRows != 102 {
		t.Fatal(got, err)
	}
	for _, raw := range []string{`null`, `[]`} {
		if _, err := parseDeviceRemoteNeighbors(json.RawMessage(raw)); err == nil {
			t.Fatal("invalid accepted")
		}
	}
}

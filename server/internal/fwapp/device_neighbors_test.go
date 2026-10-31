package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestDeviceNeighborsReadAndPrivacy(t *testing.T) {
	svc, _ := pairedMutateService(t)
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if mtype != MTypeGet || data["item"] != "neighborsLocal" || target != "02:00:00:00:00:01" {
			t.Fatal("wrong request")
		}
		return json.RawMessage(`{"code":200,"data":{"02:00:00:00:00:02":{"count":3,"cts":1700000000.5,"ts":1700000100.25,"du":5.5,"ob":0,"rb":1024,"dp":[42],"secret":"SECRET"},"invalid":{"count":1}}}`), nil
	})
	v, err := svc.GetDeviceNeighbors(context.Background(), "02:00:00:00:00:01")
	if err != nil || len(v.Neighbors) != 1 || v.SourceRows != 2 || v.Omitted != 1 || v.Neighbors[0].Count == nil || *v.Neighbors[0].Count != 3 {
		t.Fatal(v, err)
	}
	if v.Neighbors[0].SentBytes == nil || *v.Neighbors[0].SentBytes != 0 || v.Neighbors[0].ReceivedBytes == nil || *v.Neighbors[0].ReceivedBytes != 1024 {
		t.Fatal("reported byte directions lost")
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), `"dp"`) {
		t.Fatal("extra fields leaked")
	}
	if _, err = svc.GetDeviceNeighbors(context.Background(), "bad"); err == nil || calls != 1 {
		t.Fatal("invalid target reached source")
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		svc.Unpair()
		return json.RawMessage(`{"code":200,"data":{}}`), nil
	})
	if _, err = svc.GetDeviceNeighbors(context.Background(), "02:00:00:00:00:01"); err == nil {
		t.Fatal("stale pairing accepted")
	}
}
func TestDeviceNeighborsEmptyAndMalformed(t *testing.T) {
	for _, raw := range []string{`null`, `[]`} {
		if _, err := parseDeviceNeighbors(json.RawMessage(raw)); err == nil {
			t.Fatal("invalid accepted")
		}
	}
	v, err := parseDeviceNeighbors(json.RawMessage(`{}`))
	if err != nil || v.Neighbors == nil || v.SourceRows != 0 {
		t.Fatal(v, err)
	}
}

func TestDeviceNeighborsCapPreservesOmissions(t *testing.T) {
	rows := map[string]any{}
	for i := 0; i < 101; i++ {
		rows[fmt.Sprintf("02:00:00:00:00:%02X", i)] = map[string]any{"count": i}
	}
	raw, _ := json.Marshal(rows)
	v, err := parseDeviceNeighbors(raw)
	if err != nil || len(v.Neighbors) != 100 || v.SourceRows != 101 || v.Omitted != 1 {
		t.Fatal(v, err)
	}
}

func TestDeviceNeighborByteCountsRejectMalformed(t *testing.T) {
	v, err := parseDeviceNeighbors(json.RawMessage(`{"02:00:00:00:00:02":{"ob":-1,"rb":1.5}}`))
	if err != nil || len(v.Neighbors) != 1 || v.Neighbors[0].SentBytes != nil || v.Neighbors[0].ReceivedBytes != nil {
		t.Fatal(v, err)
	}
}

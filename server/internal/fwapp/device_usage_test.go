package fwapp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestDeviceUsageTargetAndPairing(t *testing.T) {
	svc, _ := pairedMutateService(t)
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if mtype != MTypeGet || data["item"] != "monthlyDataUsage" || target != "02:00:00:00:00:01" {
			t.Fatal("invalid request")
		}
		return json.RawMessage(`{"code":200,"data":{"monthlyBeginTs":1700000000,"monthlyEndTs":1702500000,"totalUpload":0,"totalDownload":42,"download":[[1700000000,42]],"secret":"SECRET"}}`), nil
	})
	view, err := svc.GetDeviceUsage(context.Background(), "02:00:00:00:00:01")
	if err != nil || view.Upload == nil || *view.Upload != 0 || view.Download == nil || *view.Download != 42 || len(view.Points) != 1 {
		t.Fatalf("%+v %v", view, err)
	}
	b, _ := json.Marshal(view)
	if strings.Contains(string(b), "SECRET") {
		t.Fatal("raw data leaked")
	}
	if _, err = svc.GetDeviceUsage(context.Background(), "arbitrary-key"); err == nil || calls != 1 {
		t.Fatal("invalid target reached source")
	}
	svc.SetSendFn(func(_ context.Context, _ Creds, _ string, _ map[string]any, _ string) (json.RawMessage, error) {
		svc.Unpair()
		return json.RawMessage(`{"code":200,"data":{}}`), nil
	})
	if _, err = svc.GetDeviceUsage(context.Background(), "02:00:00:00:00:01"); err == nil {
		t.Fatal("pairing change accepted")
	}
}
func TestDeviceUsageRejectsAmbiguousAndInvalidData(t *testing.T) {
	for _, data := range []string{`null`, `[]`, `{"monthlyBeginTs":2,"monthlyEndTs":1}`, `{"upload":[[1700000000,1],[1700000000,2]]}`} {
		svc, _ := pairedMutateService(t)
		svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
			return json.RawMessage(`{"code":200,"data":` + data + `}`), nil
		})
		if _, err := svc.GetDeviceUsage(context.Background(), "02:00:00:00:00:01"); err == nil {
			t.Fatalf("accepted %s", data)
		}
	}
}

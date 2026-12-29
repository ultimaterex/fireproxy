package fwapp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestDeviceAppUsageBoundedPrivateAndPairing(t *testing.T) {
	svc, _ := pairedMutateService(t)
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if mtype != MTypeGet || data["item"] != "appTimeUsage" || data["granularity"] != "hour" || target != "02:00:00:00:00:01" {
			t.Fatal("wrong request")
		}
		begin, b := data["begin"].(int64)
		end, e := data["end"].(int64)
		if !b || !e || end-begin != 3600 {
			t.Fatal("unbounded interval")
		}
		return json.RawMessage(`{"code":200,"data":{"appTimeUsage":{"youtube":{"category":"video","totalMins":3,"uniqueMins":2,"devices":{"SECRET":{"intervals":[1]}}},"bad secret":{"totalMins":2},"empty":{}},"internetTimeUsage":{"secret":"SECRET"}}}`), nil
	})
	v, err := svc.GetDeviceAppUsage(context.Background(), "02:00:00:00:00:01")
	if err != nil || len(v.Apps) != 1 || v.Omitted != 2 || v.Apps[0].UniqueMinutes == nil || *v.Apps[0].UniqueMinutes != 2 {
		t.Fatalf("%+v %v", v, err)
	}
	b, _ := json.Marshal(v)
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), "devices") {
		t.Fatal("private interval leaked")
	}
	if _, err = svc.GetDeviceAppUsage(context.Background(), "bad"); err == nil || calls != 1 {
		t.Fatal("invalid target reached source")
	}
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		svc.Unpair()
		return json.RawMessage(`{"code":200,"data":{"appTimeUsage":{}}}`), nil
	})
	if _, err = svc.GetDeviceAppUsage(context.Background(), "02:00:00:00:00:01"); err == nil {
		t.Fatal("pairing change accepted")
	}
}
func TestDeviceAppUsageMissingAndMalformed(t *testing.T) {
	for _, raw := range []string{`null`, `[]`, `{}`, `{"appTimeUsage":null}`} {
		if _, err := parseDeviceAppUsage(json.RawMessage(raw)); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	v, err := parseDeviceAppUsage(json.RawMessage(`{"appTimeUsage":{"a":{"totalMins":0,"uniqueMins":0},"b":{"totalMins":-1,"uniqueMins":"bad"}}}`))
	if err != nil || len(v.Apps) != 1 || v.Apps[0].TotalMinutes == nil || *v.Apps[0].TotalMinutes != 0 || v.Omitted != 1 {
		t.Fatal(v, err)
	}
}

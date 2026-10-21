package fwapp

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAlarmDetailReadOnlyAndTypedFields(t *testing.T) {
	svc, _ := pairedMutateService(t)
	svc.SetSendFn(func(ctx context.Context, c Creds, mt string, data map[string]any, target string) (json.RawMessage, error) {
		if mt != MTypeGet || data["item"] != "alarmDetail" {
			t.Fatalf("unexpected request: %s %+v", mt, data)
		}
		if data["value"].(map[string]any)["alarmID"] != "240" {
			t.Fatal(data)
		}
		return json.RawMessage(`{"code":200,"data":{"aid":"240","type":"ALARM_INTEL","result":"block","result_method":"auto","p.local_is_client":"0","p.protocol":"tcp","p.device.port":443,"p.dest.port":"12074","p.dest.ip":"198.51.100.7","p.dest.name":"example.test","p.security.tags":"[\"Scanner\"]","p.transfer.outbound.size":"0","p.transfer.inbound.size":512}}`), nil
	})
	alarm, err := svc.GetAlarmDetail(context.Background(), 240)
	if err != nil {
		t.Fatal(err)
	}
	d := alarm.Event
	if d == nil || d.Result != "block" || d.Direction != "inbound" || d.DevicePort != "443" || d.RemotePort != "12074" || len(d.Tags) != 1 || d.Upload == nil || *d.Upload != 0 || *d.Download != 512 {
		t.Fatalf("%+v", d)
	}
}
func TestAlarmEventHistoryAndDestinations(t *testing.T) {
	rows := parseAlarmSamples([]json.RawMessage{json.RawMessage(`{"aid":1,"p.totalUsage":"1024","p.begin.ts":1700000000,"p.end.ts":1700007200,"p.percentage":"82.15%","p.flows":"[{\"aggregationHost\":\"example.test\",\"count\":1024}]","e.last24.transfers":"{\"upload\":[[1700000900,20],[1700000000,0],[1700001800,\"NaN\"]],\"download\":[[1700000000,5],[1700001800,8]]}"}`)})
	d := rows[0].Event
	if d == nil || len(d.Last24History) != 3 || len(d.Destinations) != 1 || d.Destinations[0].Name != "example.test" {
		t.Fatalf("%+v", d)
	}
	if d.Last24History[0].TS != 1700000000 || d.Last24History[2].Upload != nil || d.Last24History[1].Download != nil || *d.Total != 1024 {
		t.Fatal(d.Last24History)
	}
	clone := cloneObservatorySnapshot(ObservatorySnapshot{NewAlarms: rows})
	*clone.NewAlarms[0].Event.Total = 999
	clone.NewAlarms[0].Event.Destinations[0].Name = "changed"
	if *d.Total != 1024 || d.Destinations[0].Name != "example.test" {
		t.Fatal("cache alias")
	}
}
func TestAlarmMissingDoesNotBecomeZeroOrBlocked(t *testing.T) {
	rows := parseAlarmSamples([]json.RawMessage{json.RawMessage(`{"aid":1,"p.local_is_client":false,"p.totalUsage":"bad","p.transfer.outbound.size":-1}`), json.RawMessage(`{"aid":2}`)})
	if rows[0].Event != nil || rows[1].Event != nil {
		t.Fatalf("%+v", rows)
	}
	for _, v := range []any{"NaN", "+Inf", -1.0, "12 bytes"} {
		if alarmNumber(v) != nil {
			t.Fatal(v)
		}
	}
}
func TestAlarmDetailRejectsMismatchAndInvalidID(t *testing.T) {
	svc, _ := pairedMutateService(t)
	sent := 0
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		sent++
		return json.RawMessage(`{"code":200,"data":{"aid":2}}`), nil
	})
	if _, err := svc.GetAlarmDetail(context.Background(), -1); err == nil || sent != 0 {
		t.Fatal("invalid id sent")
	}
	if _, err := svc.GetAlarmDetail(context.Background(), 1); err == nil {
		t.Fatal("wrong alarm accepted")
	}
}

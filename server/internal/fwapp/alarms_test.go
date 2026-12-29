package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"fireproxy/server/internal/tplink"
)

const alarmsStubReply = `{"code":200,"data":{"count":1,"alarms":[{"aid":"1","type":"ALARM_LARGE_UPLOAD","message":"x","timestamp":"1700000000","p.device.mac":"aa:bb:cc:dd:ee:ff","p.device.ip":"10.0.0.2","p.device.name":"box"}]}}`

func TestGetAlarmsSendsGetItem(t *testing.T) {
	svc, sent := pairedMutateService(t)
	var gotMType string
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		gotMType = mtype
		item, _ := data["item"].(string)
		*sent = append(*sent, sentCmd{item: item, data: data, target: target})
		return json.RawMessage(alarmsStubReply), nil
	})

	list, err := svc.GetAlarms(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if gotMType != MTypeGet {
		t.Fatalf("mtype %q want %q", gotMType, MTypeGet)
	}
	if len(*sent) != 1 || (*sent)[0].item != "alarms" {
		t.Fatalf("sent %+v", *sent)
	}
	val, _ := (*sent)[0].data["value"].(map[string]any)
	if val == nil {
		t.Fatalf("missing value: %+v", (*sent)[0].data)
	}
	if list.Count != 1 {
		t.Fatalf("count=%d", list.Count)
	}
	if len(list.Alarms) != 1 {
		t.Fatalf("alarms=%d", len(list.Alarms))
	}
	a := list.Alarms[0]
	if a.AID != 1 || a.Type != "ALARM_LARGE_UPLOAD" || a.Message != "x" {
		t.Fatalf("%+v", a)
	}
	if a.Timestamp != 1700000000 || a.DeviceMAC != "AA:BB:CC:DD:EE:FF" || a.DeviceIP != "10.0.0.2" || a.DeviceName != "box" {
		t.Fatalf("%+v", a)
	}
}

func TestIgnoreAlarmSendsCmd(t *testing.T) {
	svc, sent := pairedMutateService(t)
	var gotMType string
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		gotMType = mtype
		item, _ := data["item"].(string)
		*sent = append(*sent, sentCmd{item: item, data: data, target: target})
		return json.RawMessage(`{"code":200}`), nil
	})

	if err := svc.IgnoreAlarm(context.Background(), "42"); err != nil {
		t.Fatal(err)
	}
	if gotMType != MTypeCmd {
		t.Fatalf("mtype %q want %q", gotMType, MTypeCmd)
	}
	if len(*sent) != 1 || (*sent)[0].item != "alarm:ignore" {
		t.Fatalf("sent %+v", *sent)
	}
	val, _ := (*sent)[0].data["value"].(map[string]any)
	if val["alarmID"] != "42" {
		t.Fatalf("value %+v", val)
	}
}

func TestIgnoreAllAlarmsSendsCmd(t *testing.T) {
	svc, sent := pairedMutateService(t)
	svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype != MTypeCmd {
			t.Fatalf("mtype %q", mtype)
		}
		item, _ := data["item"].(string)
		*sent = append(*sent, sentCmd{item: item, data: data, target: target})
		return json.RawMessage(`{"code":200}`), nil
	})

	if err := svc.IgnoreAllAlarms(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 || (*sent)[0].item != "alarm:ignoreAll" {
		t.Fatalf("sent %+v", *sent)
	}
	val, _ := (*sent)[0].data["value"].(map[string]any)
	if val == nil {
		t.Fatalf("missing value: %+v", (*sent)[0].data)
	}
}

func TestIgnoreAlarmNotPaired(t *testing.T) {
	key, err := tplink.KeyFromEnv(strings.Repeat("11", 32))
	if err != nil {
		t.Fatal(err)
	}
	v := &CredentialVault{Store: NewMemStore(), Key: key}
	svc := NewServiceWithVault(v, NewLANClient())

	err = svc.IgnoreAlarm(context.Background(), "1")
	if !errors.Is(err, ErrNotPaired) {
		t.Fatalf("got %v want ErrNotPaired", err)
	}
}

func TestGetAlarmsRequestsBeyondDefaultPage(t *testing.T) {
	for _, n := range []int{75, maxAlarmsInbox + 1} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			svc, _ := pairedMutateService(t)
			svc.SetSendFn(func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
				value := data["value"].(map[string]any)
				if value["count"] != maxAlarmsInbox {
					t.Fatalf("count option = %v", value["count"])
				}
				rows := make([]map[string]any, n)
				for i := range rows {
					rows[i] = map[string]any{"aid": fmt.Sprint(i + 1)}
				}
				b, err := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"count": n, "alarms": rows}})
				return b, err
			})
			list, err := svc.GetAlarms(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			want := min(n, maxAlarmsInbox)
			if len(list.Alarms) != want || list.Count != int64(n) {
				t.Fatalf("got count=%d rows=%d want count=%d rows=%d", list.Count, len(list.Alarms), n, want)
			}
		})
	}
}

func TestGetAlarmsRejectsUnknownAndInconsistentCounts(t *testing.T) {
	for _, body := range []string{
		`null`, `{}`, `{"count":0}`, `{"count":0,"alarms":null}`,
		`{"count":null,"alarms":[]}`, `{"count":"0","alarms":[]}`,
		`{"count":-1,"alarms":[]}`, `{"count":0.5,"alarms":[]}`,
		`{"count":1,"alarms":[]}`, `{"count":0,"alarms":[{"aid":"1"}]}`,
		`{"count":0,"alarms":{}}`,
	} {
		t.Run(body, func(t *testing.T) {
			svc, _ := pairedMutateService(t)
			svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
				return json.RawMessage(`{"code":200,"data":` + body + `}`), nil
			})
			if list, err := svc.GetAlarms(context.Background()); err == nil || list.Alarms != nil {
				t.Fatalf("unknown/malformed read became success: %+v, %v", list, err)
			}
		})
	}
	list, err := parseAlarmsList(json.RawMessage(`{"code":200,"data":{"count":0,"alarms":[]}}`))
	if err != nil || list.Count != 0 || list.Alarms == nil || len(list.Alarms) != 0 {
		t.Fatalf("valid empty read lost: %+v, %v", list, err)
	}
}

func TestGetAlarmsDiscardsPreviousPairingRead(t *testing.T) {
	svc, _ := pairedMutateService(t)
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		svc.mu.Lock()
		svc.pairGeneration++
		svc.mu.Unlock()
		return json.RawMessage(alarmsStubReply), nil
	})
	list, err := svc.GetAlarms(context.Background())
	if !errors.Is(err, ErrNotPaired) || list.Alarms != nil {
		t.Fatalf("previous pairing alarms leaked: %+v, %v", list, err)
	}
}

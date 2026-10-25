package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func archiveReply(rows []any) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"count": len(rows), "alarms": rows}})
	return raw
}

func TestAlarmArchiveStrictReadContractAndAllowlist(t *testing.T) {
	svc, _ := pairedMutateService(t)
	reads := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
		reads++
		if kind != MTypeGet || data["item"] != "archivedAlarms" || target != "0.0.0.0" {
			t.Fatal("not the source-verified archive read")
		}
		value := data["value"].(map[string]any)
		if len(value) != 3 || value["offset"] != 0 || value["limit"] != 500 || value["beginTs"] != 0 {
			t.Fatalf("unverified range/paging %#v", value)
		}
		return archiveReply([]any{map[string]any{"aid": "42", "type": "ALARM_VIDEO", "message": "Synthetic archive observation", "timestamp": 1700000000.5, "p.device.mac": "02:00:00:00:00:01", "credential": "SECRET", "event": map[string]any{"password": "SECRET"}, "archiveTimestamp": 1700009999, "optimizer": "SECRET"}}), nil
	})
	view, err := svc.GetAlarmArchive(context.Background())
	if err != nil || reads != 1 || len(view.Alarms) != 1 || view.Alarms[0].AID != 42 || view.Alarms[0].Timestamp != 1700000000.5 || view.Alarms[0].Event != nil || view.ResponseRows != 1 || view.Omitted != 0 || view.ReadAt <= 0 || view.LimitReached {
		t.Fatalf("view %+v %v", view, err)
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "archiveTimestamp") || strings.Contains(string(encoded), "optimizer") {
		t.Fatal("archive time/attribution or private fields invented/exported")
	}
}

func TestAlarmArchiveUnknownEmptyAndBoundedOmissions(t *testing.T) {
	for _, raw := range []string{`{"code":200,"data":{}}`, `{"code":200,"data":{"alarms":null,"count":0}}`, `{"code":200,"data":{"alarms":[],"count":1}}`, `{"code":200,"data":{"alarms":"bad","count":0}}`} {
		if _, err := parseAlarmArchive(json.RawMessage(raw)); err == nil {
			t.Fatalf("malformed response became empty %s", raw)
		}
	}
	view, err := parseAlarmArchive(archiveReply([]any{}))
	if err != nil || view.Alarms == nil || len(view.Alarms) != 0 || view.ResponseRows != 0 {
		t.Fatalf("valid empty %+v %v", view, err)
	}
	rows := []any{map[string]any{"aid": 42}, map[string]any{"aid": "42"}, map[string]any{"aid": 0}, map[string]any{"aid": 1.5}, map[string]any{"aid": "9007199254740992"}, map[string]any{"aid": 43, "type": "private string", "timestamp": -1}}
	view, err = parseAlarmArchive(archiveReply(rows))
	if err != nil || len(view.Alarms) != 2 || view.Omitted != 4 || view.Alarms[1].Type != "" || view.Alarms[1].Timestamp != 0 {
		t.Fatalf("identity/unknown guards %+v %v", view, err)
	}
	rows = make([]any, 503)
	for i := range rows {
		rows[i] = map[string]any{"aid": 0}
	}
	view, err = parseAlarmArchive(archiveReply(rows))
	if err != nil || len(view.Alarms) != 0 || view.ResponseRows != 503 || view.Omitted != 503 || !view.LimitReached {
		t.Fatalf("saturation lost after invalid rows %+v %v", view, err)
	}
}

func TestAlarmArchivePairingGenerationCannotLeakOldRead(t *testing.T) {
	svc, _ := pairedMutateService(t)
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		svc.mu.Lock()
		svc.pairGeneration++
		svc.mu.Unlock()
		return archiveReply([]any{map[string]any{"aid": 42}}), nil
	})
	view, err := svc.GetAlarmArchive(context.Background())
	if !errors.Is(err, ErrNotPaired) || len(view.Alarms) != 0 {
		t.Fatalf("old pairing returned archive data %+v %v", view, err)
	}
}

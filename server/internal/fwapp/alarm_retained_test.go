package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func retainedIDsReply(ids []string) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"code": 200, "data": map[string]any{"activeAlarmIDs": ids, "archivedAlarmIDs": ids}})
	return raw
}

func TestRetainedAlarmsResolveMoreThanLegacyCapIncludingTimestampTies(t *testing.T) {
	for _, state := range []string{"active", "archived"} {
		t.Run(state, func(t *testing.T) {
			svc, _ := pairedMutateService(t)
			ids, rows := []string{}, []any{}
			for i := 1; i <= 650; i++ {
				ids = append(ids, fmt.Sprint(i))
				rows = append(rows, map[string]any{"aid": fmt.Sprint(i), "timestamp": 1700000000, "credential": "SECRET", "archiveTimestamp": 1700001000})
			}
			calls := 0
			svc.SetSendFn(func(_ context.Context, _ Creds, kind string, data map[string]any, target string) (json.RawMessage, error) {
				calls++
				if kind != MTypeGet || target != "0.0.0.0" {
					t.Fatal("not passive")
				}
				if data["item"] == "alarmIDs" {
					return retainedIDsReply(ids), nil
				}
				value := data["value"].(map[string]any)
				typ := "active"
				if state == "archived" {
					typ = "archive"
				}
				if calls != 2 || data["item"] != "alarms" || len(value) != 4 || value["count"] != 2000 || value["ts"] != int64(253402300800) || value["ts2"] != 0 || value["type"] != typ {
					t.Fatalf("unverified query %#v", data)
				}
				return archiveReply(rows), nil
			})
			view, err := svc.GetRetainedAlarms(context.Background(), state)
			if err != nil || !view.Complete || view.Missing != 0 || len(view.Alarms) != 650 || calls != 3 || view.InventoryRows != 650 || view.ResponseRows != 650 || view.ReadAt == "" {
				t.Fatalf("capture %+v %v calls%d", view, err, calls)
			}
			encoded, _ := json.Marshal(view)
			if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "archiveTimestamp") {
				t.Fatal("private or invented archive data")
			}
		})
	}
}

func TestRetainedAlarmsNeverInferCompletenessFromShortOrChangedResponses(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		rows                         []any
		after                        []string
		missing, unexpected, omitted int
		changed                      bool
	}{
		{"missing hash", []any{map[string]any{"aid": 1}}, []string{"1", "2"}, 1, 0, 0, false},
		{"new membership", []any{map[string]any{"aid": 1}, map[string]any{"aid": 2}}, []string{"1", "2", "3"}, 0, 0, 0, true},
		{"same size changed membership", []any{map[string]any{"aid": 1}, map[string]any{"aid": 2}}, []string{"1", "3"}, 0, 0, 0, true},
		{"duplicate", []any{map[string]any{"aid": 1}, map[string]any{"aid": 1}}, []string{"1", "2"}, 1, 0, 1, false},
		{"invalid", []any{map[string]any{"aid": 1}, map[string]any{"aid": 0}}, []string{"1", "2"}, 1, 0, 1, false},
		{"unexpected", []any{map[string]any{"aid": 1}, map[string]any{"aid": 3}}, []string{"1", "2"}, 1, 1, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := pairedMutateService(t)
			reads := 0
			svc.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
				if data["item"] == "alarms" {
					return archiveReply(tc.rows), nil
				}
				reads++
				if reads == 1 {
					return retainedIDsReply([]string{"1", "2"}), nil
				}
				return retainedIDsReply(tc.after), nil
			})
			view, err := svc.GetRetainedAlarms(context.Background(), "active")
			if err != nil || view.Complete || view.Missing != tc.missing || view.Unexpected != tc.unexpected || view.Omitted != tc.omitted || view.MembershipChanged != tc.changed {
				t.Fatalf("coverage %+v %v", view, err)
			}
		})
	}
}

func TestRetainedAlarmsBoundsEmptyAndFailures(t *testing.T) {
	for _, n := range []int{0, 2001} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			svc, _ := pairedMutateService(t)
			ids := []string{}
			for i := 1; i <= n; i++ {
				ids = append(ids, fmt.Sprint(i))
			}
			calls := 0
			svc.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
				calls++
				if data["item"] == "alarmIDs" {
					return retainedIDsReply(ids), nil
				}
				return archiveReply([]any{}), nil
			})
			view, err := svc.GetRetainedAlarms(context.Background(), "active")
			if err != nil || view.Complete != (n == 0) || view.Missing != n || view.Omitted != n || (n > 2000 && calls != 1) {
				t.Fatalf("bounds %+v %v calls%d", view, err, calls)
			}
		})
	}
	for _, body := range []string{`{}`, `{"activeAlarmIDs":null}`, `{"activeAlarmIDs":["1","1"]}`, `{"activeAlarmIDs":["01"]}`, `{"activeAlarmIDs":["9007199254740992"]}`} {
		svc, _ := pairedMutateService(t)
		svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
			return json.RawMessage(`{"code":200,"data":` + body + `}`), nil
		})
		if _, err := svc.GetRetainedAlarms(context.Background(), "active"); err == nil {
			t.Fatalf("accepted malformed IDs %s", body)
		}
	}
	svc, _ := pairedMutateService(t)
	calls := 0
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		calls++
		return nil, errors.New("offline")
	})
	if _, err := svc.GetRetainedAlarms(context.Background(), "other"); !errors.Is(err, ErrRetainedAlarmsInvalid) || calls != 0 {
		t.Fatal("invalid state sent")
	}
	if _, err := svc.GetRetainedAlarms(context.Background(), "active"); err == nil {
		t.Fatal("read failure became empty")
	}
}

func TestRetainedAlarmsPairChangeDiscarded(t *testing.T) {
	svc, _ := pairedMutateService(t)
	svc.SetSendFn(func(_ context.Context, _ Creds, _ string, data map[string]any, _ string) (json.RawMessage, error) {
		if data["item"] == "alarms" {
			svc.mu.Lock()
			svc.pairGeneration++
			svc.mu.Unlock()
			return archiveReply([]any{}), nil
		}
		return retainedIDsReply([]string{}), nil
	})
	if view, err := svc.GetRetainedAlarms(context.Background(), "active"); !errors.Is(err, ErrNotPaired) || len(view.Alarms) > 0 {
		t.Fatalf("pair change %+v %v", view, err)
	}
}

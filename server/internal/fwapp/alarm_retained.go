package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

const retainedAlarmLimit = 2000

var ErrRetainedAlarmsUnavailable = errors.New("retained alarm capture unavailable")
var ErrRetainedAlarmsInvalid = errors.New("invalid retained alarm state")

// Complete concerns the captured membership IDs, never an atomic source snapshot,
// historical retention, archive times, review state or an MSP period denominator.
type RetainedAlarmsView struct {
	State             string        `json:"state"`
	Alarms            []AlarmSample `json:"alarms"`
	InventoryRows     int           `json:"inventory_rows"`
	ResponseRows      int           `json:"response_rows"`
	Missing           int           `json:"missing"`
	Unexpected        int           `json:"unexpected"`
	Omitted           int           `json:"omitted"`
	Complete          bool          `json:"complete"`
	MembershipChanged bool          `json:"membership_changed"`
	Limit             int           `json:"limit"`
	ReadAt            string        `json:"read_at"`
}

func (s *Service) retainedAlarmIDs(ctx context.Context, state string) (map[int64]bool, error) {
	raw, err := s.sendGet(ctx, map[string]any{"item": "alarmIDs"})
	if err != nil {
		return nil, ErrRetainedAlarmsUnavailable
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return nil, ErrRetainedAlarmsUnavailable
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil {
		return nil, ErrRetainedAlarmsUnavailable
	}
	key := "activeAlarmIDs"
	if state == "archived" {
		key = "archivedAlarmIDs"
	}
	var ids []string
	if json.Unmarshal(fields[key], &ids) != nil || ids == nil {
		return nil, ErrRetainedAlarmsUnavailable
	}
	seen := make(map[int64]bool, len(ids))
	for _, text := range ids {
		id, err := strconv.ParseInt(text, 10, 64)
		if err != nil || id <= 0 || id > 9007199254740991 || strconv.FormatInt(id, 10) != text || seen[id] {
			return nil, ErrRetainedAlarmsUnavailable
		}
		seen[id] = true
	}
	return seen, nil
}

func (s *Service) GetRetainedAlarms(ctx context.Context, state string) (RetainedAlarmsView, error) {
	view := RetainedAlarmsView{State: state, Alarms: []AlarmSample{}, Limit: retainedAlarmLimit}
	if state != "active" && state != "archived" {
		return view, ErrRetainedAlarmsInvalid
	}
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	ids, err := s.retainedAlarmIDs(ctx, state)
	if err != nil {
		return view, err
	}
	view.InventoryRows = len(ids)
	view.Missing = len(ids)
	if len(ids) > retainedAlarmLimit {
		view.Omitted = len(ids)
	} else {
		sourceState := "active"
		if state == "archived" {
			sourceState = "archive"
		}
		// Count covers the whole bounded inventory at once, avoiding exclusive
		// timestamp paging that can skip equal-score records. The source accepts
		// an explicit lower score of zero for retained membership observations.
		raw, err := s.sendGet(ctx, map[string]any{"item": "alarms", "value": map[string]any{"count": retainedAlarmLimit, "ts": int64(253402300800), "ts2": 0, "type": sourceState}})
		if err != nil {
			return RetainedAlarmsView{}, ErrRetainedAlarmsUnavailable
		}
		parsed, err := parseAlarmArchiveBounded(raw, retainedAlarmLimit)
		if err != nil {
			return RetainedAlarmsView{}, ErrRetainedAlarmsUnavailable
		}
		view.ResponseRows, view.Omitted = parsed.ResponseRows, parsed.Omitted
		for _, alarm := range parsed.Alarms {
			if !ids[alarm.AID] {
				view.Unexpected++
				continue
			}
			view.Alarms = append(view.Alarms, alarm)
			view.Missing--
		}
		after, err := s.retainedAlarmIDs(ctx, state)
		if err != nil {
			return RetainedAlarmsView{}, err
		}
		view.MembershipChanged = len(after) != len(ids)
		for id := range ids {
			if !after[id] {
				view.MembershipChanged = true
			}
		}
		view.Complete = view.Missing == 0 && view.Unexpected == 0 && view.Omitted == 0 && !view.MembershipChanged
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return RetainedAlarmsView{}, ErrNotPaired
	}
	view.ReadAt = time.Now().UTC().Format(time.RFC3339)
	return view, nil
}

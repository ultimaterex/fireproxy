package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"time"
)

var ErrAlarmArchiveUnavailable = errors.New("archived alarm summaries unavailable")
var archiveAlarmType = regexp.MustCompile(`^ALARM_[A-Z0-9_]{1,80}$`)

type AlarmArchiveView struct {
	Alarms       []AlarmSample `json:"alarms"`
	ResponseRows int           `json:"response_rows"`
	Omitted      int           `json:"omitted"`
	LimitReached bool          `json:"limit_reached"`
	ReadAt       int64         `json:"read_at"`
}

// Archive scores are not returned by this getter. Timestamp below remains the
// alarm's event time, not its archive time or a time attributed to an optimizer.
func (s *Service) GetAlarmArchive(ctx context.Context) (AlarmArchiveView, error) {
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	raw, err := s.sendGet(ctx, map[string]any{"item": "archivedAlarms", "value": map[string]any{"offset": 0, "limit": maxAlarmsInbox, "beginTs": 0}})
	if err != nil {
		return AlarmArchiveView{}, ErrAlarmArchiveUnavailable
	}
	view, err := parseAlarmArchive(raw)
	if err != nil {
		return view, err
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return AlarmArchiveView{}, ErrNotPaired
	}
	view.ReadAt = time.Now().Unix()
	return view, nil
}

func parseAlarmArchive(raw json.RawMessage) (AlarmArchiveView, error) {
	return parseAlarmArchiveBounded(raw, maxAlarmsInbox)
}

func parseAlarmArchiveBounded(raw json.RawMessage, limit int) (AlarmArchiveView, error) {
	view := AlarmArchiveView{Alarms: []AlarmSample{}}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return view, ErrAlarmArchiveUnavailable
	}
	var source struct {
		Alarms []json.RawMessage `json:"alarms"`
		Count  *int              `json:"count"`
	}
	if json.Unmarshal(data, &source) != nil || source.Alarms == nil || source.Count == nil || *source.Count != len(source.Alarms) {
		return view, ErrAlarmArchiveUnavailable
	}
	view.ResponseRows = len(source.Alarms)
	view.LimitReached = view.ResponseRows >= limit
	rows := source.Alarms
	if len(rows) > limit {
		view.Omitted = len(rows) - limit
		rows = rows[:limit]
	}
	seen := map[int64]bool{}
	for _, raw := range rows {
		if len(raw) > 32768 {
			view.Omitted++
			continue
		}
		fields := protectionObject(raw)
		n := usageNumber(fields["aid"])
		if n == nil || *n <= 0 || math.Trunc(*n) != *n {
			view.Omitted++
			continue
		}
		id := int64(*n)
		if seen[id] {
			view.Omitted++
			continue
		}
		seen[id] = true
		text := func(key string) string {
			var value string
			if json.Unmarshal(fields[key], &value) != nil {
				return ""
			}
			return boundedEventText(value)
		}
		stamp := usageNumber(fields["timestamp"])
		if stamp == nil {
			stamp = usageNumber(fields["alarmTimestamp"])
		}
		a := AlarmSample{AID: id, Type: text("type"), Message: text("message"), DeviceMAC: NormalizeMAC(text("p.device.mac")), DeviceIP: text("p.device.ip"), DeviceName: text("p.device.name")}
		if !archiveAlarmType.MatchString(a.Type) {
			a.Type = ""
		}
		if stamp != nil && *stamp > 0 && *stamp < 253402300800 {
			a.Timestamp = *stamp
		}
		view.Alarms = append(view.Alarms, a)
	}
	return view, nil
}

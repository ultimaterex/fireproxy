package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// AlarmEvent contains reported event facts, independent of current device counters.
type AlarmEvent struct {
	Result        string               `json:"result,omitempty"`
	ResultMethod  string               `json:"result_method,omitempty"`
	Direction     string               `json:"direction,omitempty"`
	Protocol      string               `json:"protocol,omitempty"`
	DevicePort    string               `json:"device_port,omitempty"`
	DeviceVendor  string               `json:"device_vendor,omitempty"`
	Network       string               `json:"network,omitempty"`
	RemoteIP      string               `json:"remote_ip,omitempty"`
	RemoteName    string               `json:"remote_name,omitempty"`
	RemotePort    string               `json:"remote_port,omitempty"`
	Country       string               `json:"country,omitempty"`
	Category      string               `json:"category,omitempty"`
	Reason        string               `json:"reason,omitempty"`
	Percentage    string               `json:"percentage,omitempty"`
	Begin         *float64             `json:"begin,omitempty"`
	End           *float64             `json:"end,omitempty"`
	Duration      *float64             `json:"duration_seconds,omitempty"`
	Upload        *float64             `json:"upload,omitempty"`
	Download      *float64             `json:"download,omitempty"`
	Total         *float64             `json:"total,omitempty"`
	Tags          []string             `json:"tags,omitempty"`
	Destinations  []AlarmDestination   `json:"destinations,omitempty"`
	History       []AlarmTransferPoint `json:"history,omitempty"`
	Last24History []AlarmTransferPoint `json:"last24_history,omitempty"`
}
type AlarmDestination struct {
	Name    string  `json:"name"`
	Country string  `json:"country,omitempty"`
	Bytes   float64 `json:"bytes"`
}
type AlarmTransferPoint struct {
	TS       float64  `json:"ts"`
	Upload   *float64 `json:"upload,omitempty"`
	Download *float64 `json:"download,omitempty"`
}

func (s *Service) GetAlarmDetail(ctx context.Context, id int64) (AlarmSample, error) {
	if id <= 0 {
		return AlarmSample{}, fmt.Errorf("invalid alarm id")
	}
	raw, err := s.sendGet(ctx, map[string]any{"item": "alarmDetail", "value": map[string]any{"alarmID": strconv.FormatInt(id, 10)}})
	if err != nil {
		return AlarmSample{}, err
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return AlarmSample{}, err
	}
	rows := parseAlarmSamples([]json.RawMessage{data})
	if len(rows) != 1 || rows[0].AID != id {
		return AlarmSample{}, fmt.Errorf("alarm detail unavailable")
	}
	return rows[0], nil
}
func alarmNumber(v any) *float64 {
	var n float64
	switch x := v.(type) {
	case float64:
		n = x
	case string:
		var err error
		n, err = strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			return nil
		}
	default:
		return nil
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return nil
	}
	return &n
}
func alarmJSON(v any) any {
	if s, ok := v.(string); ok {
		var out any
		if len(s) <= 2_000_000 && json.Unmarshal([]byte(s), &out) == nil {
			return out
		}
	}
	return v
}
func alarmStrings(v any) []string {
	v = alarmJSON(v)
	if s, ok := v.(string); ok && s != "" {
		return []string{s}
	}
	arr, _ := v.([]any)
	out := []string{}
	for _, v := range arr {
		if s, ok := v.(string); ok && s != "" && len(out) < 64 {
			out = append(out, s)
		}
	}
	return out
}
func alarmPort(v any) string {
	if arr, ok := alarmJSON(v).([]any); ok {
		out := []string{}
		for _, v := range arr {
			if len(out) >= 32 {
				break
			}
			if n := alarmNumber(v); n != nil && *n <= 65535 && math.Trunc(*n) == *n {
				out = append(out, strconv.Itoa(int(*n)))
			}
		}
		return strings.Join(out, ", ")
	}
	if n := alarmNumber(v); n != nil && *n <= 65535 && math.Trunc(*n) == *n {
		return strconv.Itoa(int(*n))
	}
	return ""
}
func parseAlarmEvent(m map[string]any) *AlarmEvent {
	d := &AlarmEvent{
		Result: ooklaString(m, "result"), ResultMethod: ooklaString(m, "result_method"), Protocol: ooklaString(m, "p.protocol"),
		DevicePort: alarmPort(m["p.device.port"]), DeviceVendor: ooklaString(m, "p.device.macVendor"), Network: ooklaString(m, "p.intf.desc"),
		RemoteIP: ooklaString(m, "p.dest.ip"), RemoteName: ooklaString(m, "p.dest.domain", "p.dest.name"), RemotePort: alarmPort(m["p.dest.port"]),
		Country: ooklaString(m, "p.dest.country"), Category: ooklaString(m, "p.dest.category"), Reason: ooklaString(m, "p.security.reason"), Tags: alarmStrings(m["p.security.tags"]),
		Begin: alarmNumber(m["p.begin.ts"]), End: alarmNumber(m["p.end.ts"]), Duration: alarmNumber(m["p.transfer.duration"]), Upload: alarmNumber(m["p.transfer.outbound.size"]), Download: alarmNumber(m["p.transfer.inbound.size"]), Total: alarmNumber(m["p.totalUsage"]), Percentage: ooklaString(m, "p.percentage"),
		History: parseAlarmTransfers(m["e.transfers"]), Last24History: parseAlarmTransfers(m["e.last24.transfers"]),
	}
	if v := ooklaString(m, "p.local_is_client"); v == "1" {
		d.Direction = "outbound"
	} else if v == "0" {
		d.Direction = "inbound"
	}
	if flows, ok := alarmJSON(m["p.flows"]).([]any); ok {
		for _, flow := range flows {
			if len(d.Destinations) >= 100 {
				break
			}
			f, ok := flow.(map[string]any)
			if !ok {
				continue
			}
			name := ooklaString(f, "aggregationHost", "host", "ip")
			n := alarmNumber(f["count"])
			if name != "" && n != nil {
				d.Destinations = append(d.Destinations, AlarmDestination{Name: name, Country: ooklaString(f, "country"), Bytes: *n})
			}
		}
	}
	if raw, _ := json.Marshal(d); string(raw) == "{}" {
		return nil
	}
	return d
}
func parseAlarmTransfers(raw any) []AlarmTransferPoint {
	m, ok := alarmJSON(raw).(map[string]any)
	if !ok {
		return nil
	}
	points := map[float64]*AlarmTransferPoint{}
	for _, side := range []string{"upload", "download"} {
		rows, _ := alarmJSON(m[side]).([]any)
		for i, row := range rows {
			if i >= 2000 {
				break
			}
			pair, ok := row.([]any)
			if !ok || len(pair) != 2 {
				continue
			}
			ts, n := alarmNumber(pair[0]), alarmNumber(pair[1])
			if ts == nil || *ts == 0 || n == nil {
				continue
			}
			p := points[*ts]
			if p == nil {
				p = &AlarmTransferPoint{TS: *ts}
				points[*ts] = p
			}
			if side == "upload" {
				p.Upload = n
			} else {
				p.Download = n
			}
		}
	}
	out := make([]AlarmTransferPoint, 0, len(points))
	for _, p := range points {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TS < out[j].TS })
	return out
}

func cloneAlarmSamples(in []AlarmSample) []AlarmSample {
	out := append([]AlarmSample(nil), in...)
	number := func(v *float64) *float64 {
		if v == nil {
			return nil
		}
		n := *v
		return &n
	}
	points := func(in []AlarmTransferPoint) []AlarmTransferPoint {
		out := append([]AlarmTransferPoint(nil), in...)
		for i := range out {
			out[i].Upload = number(out[i].Upload)
			out[i].Download = number(out[i].Download)
		}
		return out
	}
	for i := range out {
		if in[i].Event == nil {
			continue
		}
		event := *in[i].Event
		event.Begin = number(event.Begin)
		event.End = number(event.End)
		event.Duration = number(event.Duration)
		event.Upload = number(event.Upload)
		event.Download = number(event.Download)
		event.Total = number(event.Total)
		event.Tags = append([]string(nil), event.Tags...)
		event.Destinations = append([]AlarmDestination(nil), event.Destinations...)
		event.History = points(event.History)
		event.Last24History = points(event.Last24History)
		out[i].Event = &event
	}
	return out
}

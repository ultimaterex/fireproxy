package fwapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const upstreamEventLimit = 500

// UpstreamEvent is an allowlisted observation, never a raw command/config payload.
type UpstreamEvent struct {
	ID        string   `json:"id"`
	Timestamp float64  `json:"timestamp,omitempty"` // Unix seconds; source units normalized explicitly
	Kind      string   `json:"kind"`
	Target    string   `json:"target,omitempty"`
	Actor     string   `json:"actor,omitempty"`
	Value     *float64 `json:"value,omitempty"`
	Previous  *float64 `json:"previous,omitempty"`
	Success   *bool    `json:"success,omitempty"`
}

type UpstreamEventsView struct {
	Source  string          `json:"source"`
	Begin   int64           `json:"begin"` // Unix milliseconds query bounds
	End     int64           `json:"end"`
	Limit   int             `json:"limit"`
	Events  []UpstreamEvent `json:"events"`
	Omitted int             `json:"omitted,omitempty"`
	// ResponseRows precedes local validation/deduplication and the defensive cap.
	// A short response still cannot establish exhaustion: the source can hide rows.
	ResponseRows         int    `json:"response_rows"`
	ResponseLimitReached bool   `json:"response_limit_reached"`
	RowsOmitted          int    `json:"rows_omitted,omitempty"`
	ReadAt               string `json:"read_at"`
	// Coverage is always bounded: upstream reads can hide records and swallow errors.
	Coverage string `json:"coverage"`
}

func (s *Service) GetUpstreamEvents(ctx context.Context, source string, begin, end int64) (UpstreamEventsView, error) {
	view := UpstreamEventsView{Source: source, Begin: begin, End: end, Limit: upstreamEventLimit, Events: []UpstreamEvent{}, Coverage: "bounded"}
	if begin <= 0 || end <= begin || end-begin > 31*86400000 {
		return view, fmt.Errorf("invalid event window")
	}
	value := map[string]any{}
	item := ""
	switch source {
	case "system":
		item = "events"
		value = map[string]any{"min": begin, "max": end, "limit_offset": 0, "limit_count": upstreamEventLimit, "reverse": true, "parse_json": true}
	case "activity":
		item = "actionHistory"
		value = map[string]any{"ts": float64(begin) / 1000, "ets": float64(end) / 1000, "count": upstreamEventLimit, "reverse": true}
	default:
		return view, fmt.Errorf("invalid event source")
	}
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	raw, err := s.sendGet(ctx, map[string]any{"item": item, "value": value})
	if err != nil {
		return view, err
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return view, ErrNotPaired
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return view, err
	}
	var rows []json.RawMessage
	if source == "activity" {
		var body struct {
			Actions json.RawMessage `json:"actions"`
		}
		if json.Unmarshal(data, &body) != nil || len(body.Actions) == 0 || string(body.Actions) == "null" {
			return view, fmt.Errorf("activity unavailable")
		}
		data = body.Actions
	}
	if string(data) == "null" || json.Unmarshal(data, &rows) != nil {
		return view, fmt.Errorf("events unavailable")
	}
	view.ResponseRows = len(rows)
	view.ResponseLimitReached = len(rows) >= upstreamEventLimit
	if len(rows) > upstreamEventLimit {
		view.RowsOmitted = len(rows) - upstreamEventLimit
		rows = rows[:upstreamEventLimit]
	}
	seen := map[string]bool{}
	for _, row := range rows {
		event, ok := parseUpstreamEvent(source, row)
		if !ok || event.Timestamp*1000 < float64(begin) || event.Timestamp*1000 > float64(end) {
			view.Omitted++
			continue
		}
		if seen[event.ID] {
			view.Omitted++
			continue
		}
		seen[event.ID] = true
		view.Events = append(view.Events, event)
	}
	sort.SliceStable(view.Events, func(i, j int) bool {
		if view.Events[i].Timestamp == view.Events[j].Timestamp {
			return view.Events[i].ID < view.Events[j].ID
		}
		return view.Events[i].Timestamp > view.Events[j].Timestamp
	})
	view.ReadAt = time.Now().UTC().Format(time.RFC3339Nano)
	return view, nil
}

func parseUpstreamEvent(source string, raw json.RawMessage) (UpstreamEvent, bool) {
	var root map[string]json.RawMessage
	if json.Unmarshal(raw, &root) != nil || root == nil {
		return UpstreamEvent{}, false
	}
	var stamp flexFloat
	if json.Unmarshal(root["ts"], &stamp) != nil || stamp <= 0 || math.IsNaN(float64(stamp)) || math.IsInf(float64(stamp), 0) {
		return UpstreamEvent{}, false
	}
	// Hash the complete upstream member, not timestamp/text: equal-time observations remain distinct.
	sum := sha256.Sum256(append([]byte(source+":"), raw...))
	event := UpstreamEvent{ID: hex.EncodeToString(sum[:]), Timestamp: float64(stamp)}
	if source == "system" {
		event.Timestamp /= 1000
		category := eventText(root["event_type"])
		switch category {
		case "state":
			event.Kind = eventText(root["state_type"])
			event.Target = eventText(root["state_key"])
			event.Value = eventNumber(root["state_value"])
			event.Previous = eventNumber(root["prev_state_value"])
		case "action":
			event.Kind = eventText(root["action_type"])
			event.Value = eventNumber(root["action_value"])
		default:
			event.Kind = category
		}
	} else {
		var action map[string]json.RawMessage
		_ = json.Unmarshal(root["action"], &action)
		event.Kind = eventText(action["item"])
		event.Target = eventText(root["target"])
		var info struct {
			DeviceName string `json:"deviceName"`
		}
		_ = json.Unmarshal(root["appInfo"], &info)
		event.Actor = boundedEventText(info.DeviceName)
		var success bool
		if json.Unmarshal(root["success"], &success) == nil && string(root["success"]) != "null" {
			event.Success = &success
		}
	}
	if event.Kind == "" {
		event.Kind = "unknown"
	}
	if event.Timestamp >= 253402300800 {
		return UpstreamEvent{}, false
	}
	return event, true
}

func eventText(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	return boundedEventText(s)
}
func boundedEventText(s string) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > 512 {
		s = string(r[:512])
	}
	return s
}
func eventNumber(raw json.RawMessage) *float64 {
	var n float64
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &n) != nil || math.IsNaN(n) || math.IsInf(n, 0) {
		return nil
	}
	return &n
}

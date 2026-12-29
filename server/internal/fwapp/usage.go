package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

type UsagePoint struct {
	Timestamp int64    `json:"timestamp"`
	Upload    *float64 `json:"upload,omitempty"`
	Download  *float64 `json:"download,omitempty"`
}
type UsageWAN struct {
	ID       string       `json:"id"`
	Name     string       `json:"name,omitempty"`
	Begin    *float64     `json:"begin,omitempty"`
	End      *float64     `json:"end,omitempty"`
	Upload   *float64     `json:"upload,omitempty"`
	Download *float64     `json:"download,omitempty"`
	Points   []UsagePoint `json:"points"`
}
type UsageView struct {
	WANs       []UsageWAN `json:"wans"`
	Timezone   string     `json:"timezone,omitempty"`
	CapturedAt int64      `json:"captured_at"`
}

func (s *Service) GetUsage(ctx context.Context) (UsageView, error) {
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	raw, err := s.sendGet(ctx, map[string]any{"item": "monthlyDataUsageOnWans", "value": map[string]any{}})
	if err != nil {
		return UsageView{}, err
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return UsageView{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.pairGeneration {
		return UsageView{}, ErrNotPaired
	}
	view, err := parseUsage(data)
	if err != nil {
		return view, err
	}
	snap, _, ok := s.obsCache.Get()
	if ok {
		if snap.Box != nil {
			view.Timezone = snap.Box.Timezone
		}
		names := map[string]string{}
		for _, wan := range snap.MonthlyWANs {
			names[wan.UUID] = wan.Name
		}
		for i := range view.WANs {
			view.WANs[i].Name = boundedEventText(names[view.WANs[i].ID])
		}
	}
	view.CapturedAt = time.Now().Unix()
	return view, nil
}

func parseUsage(data json.RawMessage) (UsageView, error) {
	view := UsageView{WANs: []UsageWAN{}}
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil || raw == nil {
		return view, fmt.Errorf("usage unavailable")
	}
	ids := make([]string, 0, len(raw))
	for id := range raw {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	// Hardware WAN inventories are small. Reject unexpected payloads instead of silently dropping scope.
	if len(ids) > 64 {
		return view, fmt.Errorf("invalid WAN inventory")
	}
	for _, id := range ids {
		var row map[string]json.RawMessage
		if json.Unmarshal(raw[id], &row) != nil || row == nil {
			return UsageView{}, fmt.Errorf("invalid WAN usage")
		}
		wan := UsageWAN{ID: id, Begin: usageTime(row["monthlyBeginTs"]), End: usageTime(row["monthlyEndTs"]), Upload: usageNumber(row["totalUpload"]), Download: usageNumber(row["totalDownload"]), Points: []UsagePoint{}}
		points := map[int64]*UsagePoint{}
		for _, direction := range []string{"upload", "download"} {
			var series [][]json.RawMessage
			if json.Unmarshal(row[direction], &series) != nil {
				continue
			}
			if len(series) > 64 {
				return UsageView{}, fmt.Errorf("invalid daily bucket count")
			}
			seen := map[int64]bool{}
			for _, pair := range series {
				if len(pair) != 2 {
					continue
				}
				ts := usageTime(pair[0])
				if ts == nil {
					continue
				}
				stamp := int64(*ts)
				if seen[stamp] {
					return UsageView{}, fmt.Errorf("ambiguous daily usage bucket")
				}
				seen[stamp] = true
				value := usageNumber(pair[1])
				if value == nil {
					continue
				}
				p := points[stamp]
				if p == nil {
					p = &UsagePoint{Timestamp: stamp}
					points[stamp] = p
				}
				if direction == "upload" {
					p.Upload = value
				} else {
					p.Download = value
				}
			}
		}
		for _, p := range points {
			wan.Points = append(wan.Points, *p)
		}
		sort.Slice(wan.Points, func(i, j int) bool { return wan.Points[i].Timestamp < wan.Points[j].Timestamp })
		view.WANs = append(view.WANs, wan)
	}
	return view, nil
}

func usageNumber(raw json.RawMessage) *float64 {
	raw = bytesTrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if raw[0] == '"' {
		var text string
		if json.Unmarshal(raw, &text) != nil || strings.TrimSpace(text) == "" {
			return nil
		}
	}
	var n flexFloat
	if json.Unmarshal(raw, &n) != nil || n < 0 || float64(n) > 1<<53-1 || math.IsNaN(float64(n)) || math.IsInf(float64(n), 0) {
		return nil
	}
	value := float64(n)
	return &value
}
func usageTime(raw json.RawMessage) *float64 {
	n := usageNumber(raw)
	if n == nil || *n <= 0 || *n >= 253402300800 || math.Trunc(*n) != *n {
		return nil
	}
	return n
}

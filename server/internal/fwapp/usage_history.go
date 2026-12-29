package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

type UsageHistoryWAN struct {
	ID      string     `json:"id"`
	Name    string     `json:"name,omitempty"`
	Cycles  []UsageWAN `json:"cycles"`
	Omitted int        `json:"omitted,omitempty"`
}
type UsageHistoryView struct {
	WANs       []UsageHistoryWAN `json:"wans"`
	Timezone   string            `json:"timezone,omitempty"`
	CapturedAt int64             `json:"captured_at"`
}

// GetUsageHistory reads stored prior billing cycles. The upstream API only reads
// readiness and fixed monthly keys; generation is owned by its background sensor.
func (s *Service) GetUsageHistory(ctx context.Context) (UsageHistoryView, error) {
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	raw, err := s.sendGet(ctx, map[string]any{"item": "last12monthlyDataUsageOnWans", "value": map[string]any{}})
	if err != nil {
		return UsageHistoryView{}, err
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return UsageHistoryView{}, err
	}
	view, err := parseUsageHistory(data)
	if err != nil {
		return view, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.pairGeneration {
		return UsageHistoryView{}, ErrNotPaired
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
			for j := range view.WANs[i].Cycles {
				view.WANs[i].Cycles[j].Name = view.WANs[i].Name
			}
		}
	}
	view.CapturedAt = time.Now().Unix()
	return view, nil
}

func parseUsageHistory(data json.RawMessage) (UsageHistoryView, error) {
	view := UsageHistoryView{WANs: []UsageHistoryWAN{}}
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil || root == nil {
		return view, fmt.Errorf("usage history unavailable")
	}
	if len(root) > 64 {
		return view, fmt.Errorf("invalid WAN history inventory")
	}
	ids := make([]string, 0, len(root))
	for id := range root {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		var records []json.RawMessage
		if string(root[id]) == "null" || json.Unmarshal(root[id], &records) != nil || len(records) > 12 {
			return UsageHistoryView{}, fmt.Errorf("invalid WAN history")
		}
		wan := UsageHistoryWAN{ID: id, Cycles: []UsageWAN{}}
		seen := map[float64]bool{}
		for _, raw := range records {
			var record struct {
				TS    json.RawMessage `json:"ts"`
				Stats json.RawMessage `json:"stats"`
			}
			if json.Unmarshal(raw, &record) != nil {
				wan.Omitted++
				continue
			}
			begin := usageTime(record.TS)
			var stats map[string]json.RawMessage
			if begin == nil || json.Unmarshal(record.Stats, &stats) != nil || stats == nil {
				wan.Omitted++
				continue
			}
			if seen[*begin] {
				return UsageHistoryView{}, fmt.Errorf("ambiguous historical cycle")
			}
			seen[*begin] = true
			// ts is the stored cycle start. The source does not report an end; never
			// derive one from the next retained record because intermediate cycles may be absent.
			stats["monthlyBeginTs"] = record.TS
			delete(stats, "monthlyEndTs")
			object, _ := json.Marshal(map[string]any{id: stats})
			parsed, err := parseUsage(object)
			if err != nil {
				return UsageHistoryView{}, err
			}
			wan.Cycles = append(wan.Cycles, parsed.WANs[0])
		}
		sort.Slice(wan.Cycles, func(i, j int) bool { return *wan.Cycles[i].Begin > *wan.Cycles[j].Begin })
		view.WANs = append(view.WANs, wan)
	}
	return view, nil
}

package fwapp

import (
	"encoding/json"
	"math"
	"sort"
)

// AdBlockStats excludes browsing context (in particular lastHitFlow). The source
// can return zeros after a metrics read failure and reconcile totals upward;
// these counters therefore cannot establish coverage or effective protection.
type AdBlockStats struct {
	Total24H     *float64      `json:"total_24h,omitempty"`
	Total7D      *float64      `json:"total_7d,omitempty"`
	TotalHits    *float64      `json:"total_hits,omitempty"`
	LastReset    *float64      `json:"last_reset,omitempty"`
	LastHit      *float64      `json:"last_hit,omitempty"`
	Daily        *[]AdBlockDay `json:"daily,omitempty"`
	DailyOmitted int           `json:"daily_omitted,omitempty"`
}
type AdBlockDay struct {
	Timestamp float64 `json:"timestamp"`
	Hits      float64 `json:"hits"`
}

func adBlockCount(raw json.RawMessage) *float64 {
	var value float64
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &value) != nil || value < 0 || value > 9007199254740991 || math.Trunc(value) != value {
		return nil
	}
	return &value
}
func parseAdBlockStats(raw json.RawMessage) *AdBlockStats {
	root := protectionObject(raw)
	if root == nil {
		return nil
	}
	out := &AdBlockStats{Total24H: adBlockCount(root["total24h"]), Total7D: adBlockCount(root["total7d"]), TotalHits: adBlockCount(root["totalHits"]), LastReset: protectionTimestamp(root["lastResetTs"]), LastHit: protectionTimestamp(root["lastHitTs"])}
	var rows []json.RawMessage
	if string(root["daily7d"]) == "null" || json.Unmarshal(root["daily7d"], &rows) != nil {
		return out
	}
	days := []AdBlockDay{}
	seen := map[float64]bool{}
	for _, row := range rows {
		var pair []json.RawMessage
		if json.Unmarshal(row, &pair) != nil || len(pair) != 2 {
			out.DailyOmitted++
			continue
		}
		ts, hits := protectionTimestamp(pair[0]), adBlockCount(pair[1])
		if ts == nil || hits == nil || seen[*ts] {
			out.DailyOmitted++
			continue
		}
		seen[*ts] = true
		days = append(days, AdBlockDay{Timestamp: *ts, Hits: *hits})
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Timestamp < days[j].Timestamp })
	if len(days) > 7 {
		out.DailyOmitted += len(days) - 7
		days = days[len(days)-7:]
	}
	out.Daily = &days
	return out
}

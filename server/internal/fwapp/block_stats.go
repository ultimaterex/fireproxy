package fwapp

import "encoding/json"

// RecentBlockStats summarizes the init payload, whose rows are already filtered
// and capped upstream. Counts are per entry and cannot be summed across buckets.
type RecentBlockStats struct {
	Buckets []BlockStatsBucket `json:"buckets"`
	Omitted int                `json:"omitted"`
}
type BlockStatsBucket struct {
	Timestamp float64           `json:"timestamp"`
	Duration  float64           `json:"duration"`
	Entries   []BlockStatsEntry `json:"entries"`
}
type BlockStatsEntry struct {
	Kind          string   `json:"kind"`
	Devices       *float64 `json:"devices,omitempty"`
	Destinations  *float64 `json:"destinations,omitempty"`
	Targets       *float64 `json:"targets,omitempty"`
	SampleRecords int      `json:"sample_records"`
}

func parseRecentBlockStats(raw json.RawMessage) *RecentBlockStats {
	var buckets []json.RawMessage
	if string(raw) == "null" || json.Unmarshal(raw, &buckets) != nil || buckets == nil {
		return nil
	}
	out := &RecentBlockStats{Buckets: []BlockStatsBucket{}}
	for _, rawBucket := range buckets {
		if len(out.Buckets) >= 32 {
			out.Omitted++
			continue
		}
		b := protectionObject(rawBucket)
		ts := protectionTimestamp(b["ts"])
		dur := adBlockCount(b["du"])
		var entries []json.RawMessage
		if ts == nil || dur == nil || *dur == 0 || *dur > 31536000 || string(b["blockStats"]) == "null" || json.Unmarshal(b["blockStats"], &entries) != nil || entries == nil {
			out.Omitted++
			continue
		}
		bucket := BlockStatsBucket{Timestamp: *ts, Duration: *dur, Entries: []BlockStatsEntry{}}
		seen := map[string]bool{}
		for _, rawEntry := range entries {
			e := protectionObject(rawEntry)
			kind := protectionEnum(e["key"], "block::country", "block::default_c")
			var records []json.RawMessage
			if kind == "" || seen[kind] || string(e["records"]) == "null" || json.Unmarshal(e["records"], &records) != nil || records == nil || len(records) > 5 {
				out.Omitted++
				continue
			}
			seen[kind] = true
			bucket.Entries = append(bucket.Entries, BlockStatsEntry{Kind: kind, Devices: adBlockCount(e["deviceCnt"]), Destinations: adBlockCount(e["destCnt"]), Targets: adBlockCount(e["bTargetCnt"]), SampleRecords: len(records)})
		}
		out.Buckets = append(out.Buckets, bucket)
	}
	return out
}

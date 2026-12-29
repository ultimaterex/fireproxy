package fwapp

import (
	"encoding/json"
	"net"
	"regexp"
	"strings"
)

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
	Kind           string             `json:"kind"`
	Devices        *float64           `json:"devices,omitempty"`
	Destinations   *float64           `json:"destinations,omitempty"`
	Targets        *float64           `json:"targets,omitempty"`
	SampleRecords  int                `json:"sample_records"`
	Samples        []BlockStatsSample `json:"samples,omitempty"`
	SamplesOmitted int                `json:"samples_omitted,omitempty"`
}

type BlockStatsSample struct {
	Device      string   `json:"device"`
	Destination string   `json:"destination"`
	Target      string   `json:"target,omitempty"`
	Direction   string   `json:"direction,omitempty"`
	Count       *float64 `json:"count,omitempty"`
}

var blockSampleTarget = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

func parseBlockSample(raw json.RawMessage) *BlockStatsSample {
	v := protectionObject(raw)
	if v == nil {
		return nil
	}
	mac, err := ParseMAC(protectionText(v["device"]))
	if err != nil {
		return nil
	}
	dest := protectionText(v["dest"])
	if net.ParseIP(dest) == nil {
		normalized, ok := dnsDomain(dest)
		if !ok || strings.HasPrefix(normalized, "*.") || !strings.Contains(normalized, ".") {
			return nil
		}
		dest = normalized
	}
	target := protectionText(v["bTarget"])
	if !blockSampleTarget.MatchString(target) {
		target = ""
	}
	return &BlockStatsSample{Device: mac, Destination: dest, Target: target, Direction: protectionEnum(v["fd"], "in", "out"), Count: adBlockCount(v["cnt"])}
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
			entry := BlockStatsEntry{Kind: kind, Devices: adBlockCount(e["deviceCnt"]), Destinations: adBlockCount(e["destCnt"]), Targets: adBlockCount(e["bTargetCnt"]), SampleRecords: len(records), Samples: []BlockStatsSample{}}
			for _, rawSample := range records {
				if sample := parseBlockSample(rawSample); sample != nil {
					entry.Samples = append(entry.Samples, *sample)
				} else {
					entry.SamplesOmitted++
				}
			}
			bucket.Entries = append(bucket.Entries, entry)
		}
		out.Buckets = append(out.Buckets, bucket)
	}
	return out
}

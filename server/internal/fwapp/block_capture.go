package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"
)

type BlockCapture struct {
	Begin      int64                `json:"begin"`
	End        int64                `json:"end"`
	CapturedAt int64                `json:"captured_at"`
	Buckets    []BlockCaptureBucket `json:"buckets"`
	Omitted    int                  `json:"omitted"`
}
type BlockCaptureBucket struct {
	Timestamp float64             `json:"timestamp"`
	Duration  float64             `json:"duration"`
	Entries   []BlockCaptureEntry `json:"entries"`
}
type BlockCaptureEntry struct {
	Kind          string             `json:"kind"`
	SourceRecords int                `json:"source_records"`
	Omitted       int                `json:"omitted"`
	Records       []BlockStatsSample `json:"records"`
}

// One fixed 24-hour range of bucket-start scores. Upstream can return empty
// after read errors, drops records at its own cap, and expires old buckets.
func (s *Service) GetBlockCapture(ctx context.Context) (BlockCapture, error) {
	token := s.BeginCaptureIdentity()
	if token.reason != "" {
		return BlockCapture{}, ErrNotPaired
	}
	c, ok, err := s.vault.Load()
	if err != nil || !ok || c.SymKey == "" || !s.CaptureIdentityCurrent(token) {
		return BlockCapture{}, ErrNotPaired
	}
	end := time.Now().Unix()
	begin := end - 86400
	raw, err := s.send(ctx, c, MTypeGet, map[string]any{"item": "blockStats", "value": map[string]any{"begin": begin, "end": end}}, "0.0.0.0")
	if err != nil {
		return BlockCapture{}, err
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return BlockCapture{}, err
	}
	if ctx.Err() != nil {
		return BlockCapture{}, ctx.Err()
	}
	if !s.CaptureIdentityCurrent(token) {
		return BlockCapture{}, ErrNotPaired
	}
	out, err := parseBlockCapture(data, begin, end)
	if err != nil {
		return BlockCapture{}, err
	}
	if ctx.Err() != nil {
		return BlockCapture{}, ctx.Err()
	}
	if !s.CaptureIdentityCurrent(token) {
		return BlockCapture{}, ErrNotPaired
	}
	out.Begin = begin
	out.End = end
	out.CapturedAt = time.Now().Unix()
	return out, nil
}
func parseBlockCapture(data json.RawMessage, begin, end int64) (BlockCapture, error) {
	root := protectionObject(data)
	if root == nil {
		return BlockCapture{}, fmt.Errorf("block capture unavailable")
	}
	var buckets []json.RawMessage
	if string(root["blockStats"]) == "null" || json.Unmarshal(root["blockStats"], &buckets) != nil || buckets == nil {
		return BlockCapture{}, fmt.Errorf("block capture unavailable")
	}
	out := BlockCapture{Buckets: []BlockCaptureBucket{}}
	total := 0
	seenBuckets := map[float64]bool{}
	for _, rawBucket := range buckets {
		if len(out.Buckets) >= 32 {
			out.Omitted++
			continue
		}
		b := protectionObject(rawBucket)
		ts := protectionTimestamp(b["ts"])
		dur := adBlockCount(b["du"])
		var entries []json.RawMessage
		if ts == nil || math.Trunc(*ts) != *ts || *ts < float64(begin) || *ts >= float64(end) || seenBuckets[*ts] || dur == nil || *dur == 0 || *dur > 31536000 || string(b["blockStats"]) == "null" || json.Unmarshal(b["blockStats"], &entries) != nil || entries == nil {
			out.Omitted++
			continue
		}
		seenBuckets[*ts] = true
		bucket := BlockCaptureBucket{Timestamp: *ts, Duration: *dur, Entries: []BlockCaptureEntry{}}
		seen := map[string]bool{}
		for _, rawEntry := range entries {
			e := protectionObject(rawEntry)
			kind := protectionEnum(e["key"], "block::country", "block::default_c")
			var records []json.RawMessage
			if kind == "" || seen[kind] || string(e["records"]) == "null" || json.Unmarshal(e["records"], &records) != nil || records == nil {
				out.Omitted++
				continue
			}
			seen[kind] = true
			entry := BlockCaptureEntry{Kind: kind, SourceRecords: len(records), Records: []BlockStatsSample{}}
			for i, rawRecord := range records {
				if i >= 400 || total >= 1000 {
					entry.Omitted++
					continue
				}
				sample := parseBlockSample(rawRecord)
				if sample == nil {
					entry.Omitted++
					continue
				}
				entry.Records = append(entry.Records, *sample)
				total++
			}
			bucket.Entries = append(bucket.Entries, entry)
		}
		out.Buckets = append(out.Buckets, bucket)
	}
	return out, nil
}

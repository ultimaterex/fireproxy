package fwapp

import (
	"encoding/json"
	"math"
	"sort"
)

// ExternalScanView is a bounded view of persisted init extScan records for current
// WANs. It is not the mutating externalScanResults getter or a live job monitor.
type ExternalScanView struct {
	WANs        []ExternalScanWAN `json:"wans"`
	WANsOmitted int               `json:"wans_omitted,omitempty"`
	InvalidWANs int               `json:"invalid_wans,omitempty"`
}
type ExternalScanWAN struct {
	ID              string               `json:"id"`
	State           string               `json:"state,omitempty"`
	Started         *float64             `json:"started,omitempty"`
	Ended           *float64             `json:"ended,omitempty"`
	ReportedBatches *int                 `json:"reported_batches,omitempty"`
	Reports         []ExternalScanReport `json:"reports,omitempty"`
	ReportsOmitted  int                  `json:"reports_omitted,omitempty"`
	InvalidReports  int                  `json:"invalid_reports,omitempty"`
}
type ExternalScanReport struct {
	Index           int   `json:"index"`
	ReportedEntries *int  `json:"reported_entries,omitempty"`
	Ports           []int `json:"ports,omitempty"`
	EntriesOmitted  int   `json:"entries_omitted,omitempty"`
	InvalidEntries  int   `json:"invalid_entries,omitempty"`
}

func parseExternalScan(raw json.RawMessage) *ExternalScanView {
	root := protectionObject(raw)
	if root == nil {
		return nil
	}
	out := &ExternalScanView{WANs: []ExternalScanWAN{}}
	ids := make([]string, 0, len(root))
	for id := range root {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) > 32 {
		out.WANsOmitted = len(ids) - 32
		ids = ids[:32]
	}
	for _, id := range ids {
		record := protectionObject(root[id])
		if record == nil || id == "" || boundedEventText(id) != id {
			out.InvalidWANs++
			continue
		}
		wan := ExternalScanWAN{ID: id, State: protectionEnum(record["state"], "idle", "scanning"), Started: protectionTimestamp(record["ts"]), Ended: protectionTimestamp(record["ets"])}
		var batches []json.RawMessage
		if raw, ok := record["result"]; ok && string(raw) != "null" && json.Unmarshal(raw, &batches) == nil {
			count := len(batches)
			wan.ReportedBatches = &count
			if len(batches) > 8 {
				wan.ReportsOmitted = len(batches) - 8
				batches = batches[:8]
			}
			for index, batch := range batches {
				object := protectionObject(batch)
				if object == nil {
					wan.InvalidReports++
					continue
				}
				report := ExternalScanReport{Index: index}
				var entries []json.RawMessage
				if raw, ok := object["scan"]; ok && string(raw) != "null" && json.Unmarshal(raw, &entries) == nil {
					count := len(entries)
					report.ReportedEntries = &count
					if len(entries) > 128 {
						report.EntriesOmitted = len(entries) - 128
						entries = entries[:128]
					}
					for _, rawEntry := range entries {
						entry := protectionObject(rawEntry)
						port := protectionNumber(entry["portid"])
						if port == nil || *port < 1 || *port > 65535 || math.Trunc(*port) != *port {
							report.InvalidEntries++
							continue
						}
						report.Ports = append(report.Ports, int(*port))
					}
				}
				wan.Reports = append(wan.Reports, report)
			}
		}
		out.WANs = append(out.WANs, wan)
	}
	return out
}

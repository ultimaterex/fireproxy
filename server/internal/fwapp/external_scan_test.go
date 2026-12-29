package fwapp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestExternalScanAllowlistAndUnknownCoverage(t *testing.T) {
	raw := []byte(`{"extScan":{"wan-test":{"ts":1700000000,"ets":1700000010,"state":"idle","token":"SECRET","result":[{"address":"SECRET_IP","scan":[{"portid":"443","password":"SECRET"},{"portid":22},{"portid":0},{"portid":65536},{"portid":1.5}]}]},"wan-unknown":{"state":"unexpected","result":[{}]},"wan-empty":{"result":[]}}}`)
	view := parseProtectionInit(raw)
	if view == nil || view.ExternalScan == nil || len(view.ExternalScan.WANs) != 3 {
		t.Fatal("ext-only init missing")
	}
	var report ExternalScanReport
	for _, wan := range view.ExternalScan.WANs {
		switch wan.ID {
		case "wan-test":
			if wan.State != "idle" || wan.Started == nil || *wan.Started != 1700000000 || wan.ReportedBatches == nil || *wan.ReportedBatches != 1 {
				t.Fatal("metadata missing")
			}
			report = wan.Reports[0]
		case "wan-unknown":
			if wan.State != "" || wan.Reports[0].ReportedEntries != nil {
				t.Fatal("unknown fabricated")
			}
		case "wan-empty":
			if wan.ReportedBatches == nil || *wan.ReportedBatches != 0 {
				t.Fatal("explicit empty lost")
			}
		}
	}
	if report.ReportedEntries == nil || *report.ReportedEntries != 5 || len(report.Ports) != 2 || report.Ports[0] != 443 || report.InvalidEntries != 3 {
		t.Fatal("port validation")
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "password") {
		t.Fatal("unknown source fields leaked")
	}
	clone := cloneProtectionView(view)
	for i := range clone.ExternalScan.WANs {
		if len(clone.ExternalScan.WANs[i].Reports) > 0 && len(clone.ExternalScan.WANs[i].Reports[0].Ports) > 0 {
			clone.ExternalScan.WANs[i].Reports[0].Ports[0] = 123
		}
	}
	after, _ := json.Marshal(view)
	if string(after) != string(encoded) {
		t.Fatal("clone shared nested ports")
	}
}
func TestExternalScanBoundsAndMalformedData(t *testing.T) {
	for _, raw := range []string{"null", "[]", "invalid"} {
		if parseExternalScan([]byte(raw)) != nil {
			t.Fatal("malformed became observed empty")
		}
	}
	entries := make([]any, 140)
	for i := range entries {
		entries[i] = map[string]any{"portid": 443}
	}
	batches := make([]any, 10)
	for i := range batches {
		batches[i] = map[string]any{"scan": entries}
	}
	root := map[string]any{}
	for i := 0; i < 35; i++ {
		root[fmt.Sprintf("wan-%02d", i)] = map[string]any{"result": batches}
	}
	raw, _ := json.Marshal(root)
	view := parseExternalScan(raw)
	if len(view.WANs) != 32 || view.WANsOmitted != 3 || view.WANs[0].ReportsOmitted != 2 || len(view.WANs[0].Reports) != 8 || view.WANs[0].Reports[0].EntriesOmitted != 12 || len(view.WANs[0].Reports[0].Ports) != 128 {
		t.Fatal("bounds not enforced")
	}
	empty := parseExternalScan([]byte(`{}`))
	if empty == nil || len(empty.WANs) != 0 {
		t.Fatal("explicit empty missing")
	}
}

package fwapp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPassiveScanFindingMetadataExcludesCredentialsAndRawTargets(t *testing.T) {
	raw := []byte(`{"weakPasswordScanResult":{"tasks":{"opaque-task":{"ts":1700000000,"results":[{"host":"02:00:00:00:00:01","ts":1700000005,"result":[{"username":"SECRET_USER","password":"SECRET_PASSWORD","protocol":"tcp","port":22,"serviceName":"SSH","banner":"SECRET_BANNER"},{"protocol":"tcp","port":"22","serviceName":"SSH","password":"OTHER_SECRET"},{"protocol":"SECRET_PROTOCOL","port":0,"serviceName":"SECRET_SERVICE"}]},{"host":"SECRET_GUID","result":[]}]}}}}`)
	view := parseProtectionInit(raw)
	rows := *view.Scan.Latest.ResultRows
	if len(rows) != 2 || rows[0].Device != "02:00:00:00:00:01" || len(rows[0].ID) != 64 || *rows[0].FindingRecords != 3 || len(rows[0].Groups) != 2 || rows[1].Device != "" || *rows[1].FindingRecords != 0 {
		t.Fatal("unexpected metadata", rows)
	}
	known := false
	for _, group := range rows[0].Groups {
		if group.Port != nil && *group.Port == 22 && group.Protocol == "tcp" && group.Service == "ssh" && group.Records == 2 {
			known = true
		}
	}
	if !known {
		t.Fatal("same service findings not grouped")
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "username") || strings.Contains(string(encoded), "password") || strings.Contains(string(encoded), "banner") {
		t.Fatal("credential/free text copied", string(encoded))
	}
	clone := cloneProtectionView(view)
	*(*clone.Scan.Latest.ResultRows)[0].FindingRecords = 999
	if *(*view.Scan.Latest.ResultRows)[0].FindingRecords != 3 {
		t.Fatal("cache clone aliases findings")
	}
	again := parseProtectionInit(raw)
	if (*again.Scan.Latest.ResultRows)[0].ID != rows[0].ID {
		t.Fatal("unstable source identity")
	}
}
func TestPassiveScanResultUnknownEmptyAndBoundedDetails(t *testing.T) {
	view := parseProtectionInit([]byte(`{"weakPasswordScanResult":{"tasks":{"t":{"results":[{"result":null},{"result":[]},null]}}}}`))
	task := view.Scan.Latest
	if task.ResultRows == nil || len(*task.ResultRows) != 2 || task.ResultsOmitted != 1 || task.Findings != nil || (*task.ResultRows)[0].FindingRecords != nil || *(*task.ResultRows)[1].FindingRecords != 0 {
		t.Fatal("unknown/empty/invalid collapsed", task)
	}
	findings := make([]any, maxScanFindingsPerTarget+3)
	for i := range findings {
		findings[i] = map[string]any{"port": 21, "protocol": "tcp", "serviceName": "FTP", "password": "SECRET"}
	}
	raw, _ := json.Marshal(map[string]any{"host": "02:00:00:00:00:01", "result": findings})
	inputs := make([]json.RawMessage, maxScanTargets+2)
	for i := range inputs {
		inputs[i] = raw
	}
	rows, omitted := passiveScanHosts("opaque", inputs)
	if len(rows) != maxScanTargets || omitted != 2 || rows[0].FindingsOmitted != 3 || *rows[0].FindingRecords != maxScanFindingsPerTarget+3 || rows[0].Groups[0].Records != maxScanFindingsPerTarget {
		t.Fatal("details not bounded or counted honestly")
	}
	empty := parseProtectionInit([]byte(`{"weakPasswordScanResult":{"tasks":{"t":{"results":[]}}}}`)).Scan.Latest
	if empty.ResultRows == nil || len(*empty.ResultRows) != 0 || empty.Findings == nil || *empty.Findings != 0 {
		t.Fatal("known empty result not retained")
	}
	unknown := parseProtectionInit([]byte(`{"weakPasswordScanResult":{"tasks":{"t":{}}}}`)).Scan.Latest
	if unknown.ResultRows != nil || unknown.ReportedHosts != nil {
		t.Fatal("missing results became empty")
	}
}

func TestPassiveScanResultIdentityChangesWithReusedLatestTaskKey(t *testing.T) {
	first := parseProtectionInit([]byte(`{"weakPasswordScanResult":{"tasks":{"latest":{"ts":1700000000,"results":[{"host":"02:00:00:00:00:01","result":[]}]}}}}`))
	next := parseProtectionInit([]byte(`{"weakPasswordScanResult":{"tasks":{"latest":{"ts":1700000100,"results":[{"host":"02:00:00:00:00:01","result":[]}]}}}}`))
	if (*first.Scan.Latest.ResultRows)[0].ID == (*next.Scan.Latest.ResultRows)[0].ID {
		t.Fatal("new task reused old result identity")
	}
}

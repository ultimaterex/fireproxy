package inventory

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseDAPReportedCoverageAndTimestamp(t *testing.T) {
	value := ParseDAP([]byte(`{"state":"learning","lastUpdated":"1700000000.25","learnedCount":0,"allowedDomains":[],"password":"SECRET","domainsBlockedByRules":["private.invalid"]}`))
	if value == nil || value.UpdatedAt == nil || *value.UpdatedAt != 1700000000.25 || !value.CountCoverage["learned"] || !value.CountCoverage["trusted"] || !value.CountCoverage["blocked"] || value.Trusted != 0 || value.Blocked != 1 {
		t.Fatalf("DAP coverage %+v", value)
	}
	raw, _ := json.Marshal(value)
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "private.invalid") {
		t.Fatal("raw DAP targets/secrets escaped")
	}
	partial := ParseDAP([]byte(`{"state":"optimizing","lastUpdated":null}`))
	if partial == nil || partial.UpdatedAt != nil || partial.CountCoverage["trusted"] || partial.CountCoverage["blocked"] || partial.CountCoverage["learned"] {
		t.Fatal("missing counts/timestamp invented")
	}
}

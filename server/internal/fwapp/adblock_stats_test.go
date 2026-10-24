package fwapp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestAdBlockStatsAllowlistAndUnknownCoverage(t *testing.T) {
	view := parseProtectionInit([]byte(`{"extension":{"adblockStats":{"total24h":0,"total7d":4,"totalHits":9,"lastResetTs":1700000000,"lastHitTs":1700000100,"daily7d":[[1700000100,4],[1700000000,0]],"lastHitFlow":{"host":"SECRET","domain":"SECRET"},"token":"SECRET"}}}`))
	stats := view.AdBlockStats
	if stats == nil || stats.Total24H == nil || *stats.Total24H != 0 || *stats.Total7D != 4 || *stats.TotalHits != 9 || stats.LastReset == nil || stats.LastHit == nil || stats.Daily == nil || len(*stats.Daily) != 2 || (*stats.Daily)[0].Hits != 0 {
		t.Fatalf("missing exact counters %+v", stats)
	}
	raw, _ := json.Marshal(view)
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "lastHitFlow") {
		t.Fatal("browsing context escaped")
	}
	cloned := cloneProtectionView(view)
	(*cloned.AdBlockStats.Daily)[0].Hits = 42
	*cloned.AdBlockStats.Total24H = 42
	if (*stats.Daily)[0].Hits != 0 || *stats.Total24H != 0 {
		t.Fatal("stats cache clone aliases")
	}
	for _, raw := range []string{`{}`, `{"extension":{}}`, `{"extension":{"adblockStats":null}}`, `{"extension":{"adblockStats":[]}}`} {
		if view := parseProtectionInit([]byte(raw)); view != nil && view.AdBlockStats != nil {
			t.Fatal("absent stats fabricated")
		}
	}
	stats = parseAdBlockStats(json.RawMessage(`{"total24h":null,"total7d":"0","totalHits":-1,"lastResetTs":0,"lastHitTs":null,"daily7d":null}`))
	if stats == nil || stats.Total24H != nil || stats.Total7D != nil || stats.TotalHits != nil || stats.LastReset != nil || stats.LastHit != nil || stats.Daily != nil {
		t.Fatal("unknown values became zeros")
	}
}

func TestAdBlockStatsInvalidRowsPrecisionAndBound(t *testing.T) {
	for _, value := range []string{`-1`, `0.5`, `"1"`, `true`, `9007199254740992`, `1e100`} {
		if adBlockCount(json.RawMessage(value)) != nil {
			t.Fatalf("unsafe count %s", value)
		}
	}
	rows := []string{`[1700000000,2]`, `[1700000000,3]`, `[0,1]`, `[1700000001,-1]`, `[1700000002,1,2]`, `{}`}
	for i := 1; i <= 9; i++ {
		rows = append(rows, fmt.Sprintf("[%d,%d]", 1700000000+i, i))
	}
	stats := parseAdBlockStats(json.RawMessage(`{"daily7d":[` + strings.Join(rows, ",") + `]}`))
	if stats.Daily == nil || len(*stats.Daily) != 7 || stats.DailyOmitted != 8 || (*stats.Daily)[0].Timestamp != 1700000003 {
		t.Fatalf("incorrect rows %+v", stats)
	}
}

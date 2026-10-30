package fwapp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRecentBlockStatsBoundedAndRedacted(t *testing.T) {
	raw := []byte(`{"recentBlockStats":[{"ts":1700000000,"du":86400,"blockStats":[{"key":"block::country","deviceCnt":2,"destCnt":0,"records":[{"device":"SECRET","dest":"SECRET"}]},{"key":"unknown SECRET","records":[]}]},{"ts":-1,"du":3,"blockStats":[]}]}`)
	v := parseProtectionInit(raw)
	if v == nil || v.RecentBlockStats == nil || len(v.RecentBlockStats.Buckets) != 1 || v.RecentBlockStats.Omitted != 2 {
		t.Fatalf("bad capture %+v", v)
	}
	e := v.RecentBlockStats.Buckets[0].Entries[0]
	if e.Devices == nil || *e.Devices != 2 || e.Destinations == nil || *e.Destinations != 0 || e.SampleRecords != 1 {
		t.Fatal(e)
	}
	b, _ := json.Marshal(cloneProtectionView(v))
	if strings.Contains(string(b), "SECRET") {
		t.Fatal("sensitive sample leaked")
	}
	for _, raw := range []string{`{"recentBlockStats":null}`, `{"recentBlockStats":{}}`} {
		if v := parseProtectionInit([]byte(raw)); v != nil && v.RecentBlockStats != nil {
			t.Fatal("invalid stats accepted")
		}
	}
}

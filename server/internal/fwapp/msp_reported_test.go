package fwapp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMSPReportedAllowlistAndUnknowns(t *testing.T) {
	raw := []byte(`{"mspData":{"alarmSummary":{"create":0,"ignore":162,"review":103,"token":"SECRET"},"features":{"fireAI":true,"other":"SECRET"},"config":{"alarms":{"apply":{"default":{"state":"ready","token":"SECRET"},"intel":{"state":"pending"},"large_upload":{"state":"unexpected SECRET"},"evil":{"state":"ready"}}}},"jwtToken":"SECRET"}}`)
	view := parseProtectionInit(raw)
	if view == nil || view.MSPReported == nil {
		t.Fatal("reported source absent")
	}
	m := view.MSPReported
	if m.Create == nil || *m.Create != 0 || m.Review == nil || *m.Review != 103 || m.FireAI == nil || !*m.FireAI || len(m.AlarmApply) != 2 {
		t.Fatalf("bad view: %+v", m)
	}
	b, _ := json.Marshal(cloneProtectionView(view))
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), "jwtToken") {
		t.Fatal("private source fields leaked")
	}
	for _, raw := range []string{`{"mspData":null}`, `{"mspData":[]}`, `{"other":true}`} {
		if v := parseProtectionInit([]byte(raw)); v != nil && v.MSPReported != nil {
			t.Fatal("invalid source accepted")
		}
	}
	v := parseProtectionInit([]byte(`{"mspData":{"alarmSummary":{"create":-1,"ignore":1.5,"review":"42"},"features":{"fireAI":"true"}}}`))
	if v.MSPReported.Create != nil || v.MSPReported.Ignore != nil || v.MSPReported.Review != nil || v.MSPReported.FireAI != nil || v.MSPReported.AlarmApply == nil {
		t.Fatal("malformed values became valid")
	}
}

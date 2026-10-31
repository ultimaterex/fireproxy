package fwapp

import "testing"

func TestReportedBootMarkerPreservesUnknownAndFalse(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want *bool
	}{{`{"bootingComplete":true}`, boolp(true)}, {`{"bootingComplete":false}`, boolp(false)}, {`{"bootingComplete":"false"}`, nil}, {`{"bootingComplete":null}`, nil}} {
		v := parseProtectionInit([]byte(tc.raw))
		if tc.want == nil {
			if v != nil && v.BootComplete != nil {
				t.Fatal("invalid marker accepted")
			}
			continue
		}
		if v == nil || v.BootComplete == nil || *v.BootComplete != *tc.want {
			t.Fatal("marker lost")
		}
	}
}
func boolp(v bool) *bool { return &v }

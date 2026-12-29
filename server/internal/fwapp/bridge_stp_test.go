package fwapp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRouterBridgeSTPCapture(t *testing.T) {
	v := parseProtectionInit([]byte(`{"stpStatus":{"eth1":{"role":"root","state":"forwarding","secret":"SECRET"},"bad private":{"role":"root"},"eth2":{"role":"future","state":"discarding"}}}`))
	if v == nil || v.RouterBridgeSTP == nil || len(v.RouterBridgeSTP.Ports) != 2 || v.RouterBridgeSTP.Omitted != 1 {
		t.Fatalf("unexpected %+v", v)
	}
	if v.RouterBridgeSTP.Ports[1].Role != "" || v.RouterBridgeSTP.Ports[1].State != "discarding" {
		t.Fatal("unknown role not withheld")
	}
	b, _ := json.Marshal(cloneProtectionView(v))
	if strings.Contains(string(b), "SECRET") || strings.Contains(string(b), "bad private") {
		t.Fatal("private data leaked")
	}
	v = parseProtectionInit([]byte(`{"stpStatus":{}}`))
	if v == nil || v.RouterBridgeSTP == nil || v.RouterBridgeSTP.Ports == nil {
		t.Fatal("empty source not preserved")
	}
	for _, raw := range []string{`{"stpStatus":null}`, `{"stpStatus":[]}`} {
		v = parseProtectionInit([]byte(raw))
		if v != nil && v.RouterBridgeSTP != nil {
			t.Fatal("invalid source")
		}
	}
}

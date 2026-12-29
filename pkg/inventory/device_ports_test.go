package inventory

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDevicePortsAllowlistAndUnknownCoverage(t *testing.T) {
	value := ParseDevicePorts([]byte(`{"lastActiveTimestamp":1700000000.25,"tcp":[443,443,"8443",0,65536,1.5,"SECRET"],"udp":[],"username":"SECRET","service":{"password":"SECRET"}}`))
	if value == nil || value.ObservedAt == nil || *value.ObservedAt != 1700000000.25 || len(value.Protocols) != 2 || len(value.Protocols[0].Ports) != 2 || value.Protocols[0].Invalid != 4 || value.Protocols[1].Ports == nil {
		t.Fatalf("unexpected parsed observations: %+v", value)
	}
	raw, _ := json.Marshal(value)
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "password") {
		t.Fatal("unallowlisted metadata escaped")
	}
	unknown := ParseDevicePorts([]byte(`{"tcp":null}`))
	if unknown == nil || len(unknown.Protocols) != 0 || unknown.InvalidProtocols != 1 {
		t.Fatal("null protocol became a known empty scan")
	}
	for _, raw := range []string{"", "null", "[]", "{", `{"opaque":"SECRET"}`, strings.Repeat(" ", 128*1024+1)} {
		if ParseDevicePorts([]byte(raw)) != nil {
			t.Fatal("unsupported data produced observations")
		}
	}
}

func TestDevicePortsBoundsAndClone(t *testing.T) {
	raw := `{"tcp":[` + strings.Repeat("443,", 260) + `80],"lastActiveTimestamp":1700000000}`
	value := ParseDevicePorts([]byte(raw))
	if value.Protocols[0].Omitted != 5 || len(value.Protocols[0].Ports) != 1 {
		t.Fatal("protocol bound or replay dedup failed")
	}
	copy := CloneDevicePorts(value)
	copy.Protocols[0].Ports[0] = 22
	*copy.ObservedAt = 1
	if value.Protocols[0].Ports[0] != 443 || *value.ObservedAt != 1700000000 {
		t.Fatal("port observations shared mutable state")
	}
}

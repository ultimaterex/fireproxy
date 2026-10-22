package fwapp

import (
	"fireproxy/pkg/inventory"
	"testing"
)

func TestCloneDeviceTrafficIsolation(t *testing.T) {
	n := int64(8)
	source := inventory.Device{Traffic24h: &inventory.DeviceTraffic{Upload: &n, Points: []inventory.DeviceTrafficPoint{{TS: 1, Upload: &n}}}, DAP: &inventory.DAP{CountCoverage: map[string]bool{"learned": true}}}
	copy := cloneObservatoryDevice(source)
	*copy.Traffic24h.Upload = 99
	*copy.Traffic24h.Points[0].Upload = 88
	copy.DAP.CountCoverage["learned"] = false
	if n != 8 || !source.DAP.CountCoverage["learned"] {
		t.Fatal("cached device data mutated through clone")
	}
}

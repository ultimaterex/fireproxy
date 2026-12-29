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

func TestCloneDeviceDestinationIsolation(t *testing.T) {
	up, down := int64(42), int64(50)
	source := inventory.Device{Destinations24h: &inventory.DeviceDestinations{Begin: 100, End: 200, Rows: []inventory.DeviceDestination{{ID: "synthetic.example", Upload: &up, Download: &down}}}}
	cloned := cloneObservatoryDevice(source)
	*cloned.Destinations24h.Rows[0].Upload = 99
	*cloned.Destinations24h.Rows[0].Download = 99
	cloned.Destinations24h.Begin = 1
	cloned.Destinations24h.Rows[0].ID = "changed"
	if up != 42 || down != 50 || source.Destinations24h.Begin != 100 || source.Destinations24h.Rows[0].ID != "synthetic.example" {
		t.Fatal("cached destination sample mutated through returned clone")
	}
}

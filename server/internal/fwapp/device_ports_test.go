package fwapp

import "testing"

func TestInitSavedDevicePortsAndCacheIsolation(t *testing.T) {
	devices := parseInitDevices([]rawObsHost{{MAC: "02:00:00:00:00:01", OpenPorts: []byte(`{"tcp":[443],"lastActiveTimestamp":1700000000}`)}})
	if len(devices) != 1 || devices[0].Ports == nil || devices[0].Ports.Protocols[0].Ports[0] != 443 {
		t.Fatal("init host observations discarded")
	}
	copy := cloneObservatoryDevice(devices[0])
	copy.Ports.Protocols[0].Ports[0] = 22
	if devices[0].Ports.Protocols[0].Ports[0] != 443 {
		t.Fatal("cache clone shares saved port data")
	}
}

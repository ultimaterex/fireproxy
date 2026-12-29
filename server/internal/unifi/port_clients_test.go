package unifi

import (
	"testing"

	"fireproxy/pkg/inventory"
)

func TestApplyStationPortClients(t *testing.T) {
	snap := Snapshot{Switches: []inventory.Switch{{
		MAC: "02:00:00:00:00:20", Name: "USW Flex 2.5G 8", Source: "unifi",
		Ports: []inventory.SwitchPort{{ID: "3"}, {ID: "5"}},
	}}}
	sta := map[string]Station{
		"02:00:00:00:00:10": {MAC: "02:00:00:00:00:10", SWMAC: "02:00:00:00:00:20", SWPort: 3, Wired: true},
		"02:00:00:00:00:30": {MAC: "02:00:00:00:00:30", SWMAC: "02:00:00:00:00:20", SWPort: 5, Wired: true},
	}
	ApplyStationPortClients(&snap, sta)
	p3 := snap.Switches[0].Ports[0].Clients
	if len(p3) != 1 || p3[0] != "02:00:00:00:00:10" {
		t.Fatalf("port3 clients: %+v", p3)
	}
	p5 := snap.Switches[0].Ports[1].Clients
	if len(p5) != 1 || p5[0] != "02:00:00:00:00:30" {
		t.Fatalf("port5 clients: %+v", p5)
	}
}

func TestStationPortClientsExcludeWirelessStaleBindings(t *testing.T) {
	snap := Snapshot{Switches: []inventory.Switch{{MAC: "02:AB:CD:00:00:20", Ports: []inventory.SwitchPort{{ID: "3"}}}}}
	stations := map[string]Station{
		"wireless":          {MAC: "02:00:00:00:00:10", SWMAC: "02:AB:CD:00:00:20", SWPort: 3, Wired: false},
		"wireless-new-port": {MAC: "02:00:00:00:00:11", SWMAC: "02:AB:CD:00:00:20", SWPort: 99, Wired: false},
		"wired":             {MAC: "02:00:00:00:00:12", SWMAC: " 02:ab:cd:00:00:20 ", SWPort: 3, Wired: true},
		"self":              {MAC: "02:AB:CD:00:00:20", SWMAC: "02:AB:CD:00:00:20", SWPort: 3, Wired: true},
	}
	ApplyStationPortClients(&snap, stations)
	ApplyStationPortClients(&snap, stations)
	if len(snap.Switches[0].Ports) != 1 {
		t.Fatal("stale wireless station fabricated a physical port")
	}
	clients := snap.Switches[0].Ports[0].Clients
	if len(clients) != 1 || clients[0] != "02:00:00:00:00:12" {
		t.Fatalf("wireless/self/duplicate association escaped: %+v", clients)
	}
}

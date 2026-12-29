package snapshot

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDNSRestartObservationWireCompatibility(t *testing.T) {
	var legacy Snapshot
	if err := json.Unmarshal([]byte(`{"dns_restarts":0}`), &legacy); err != nil || legacy.DNSRestartsObserved != nil {
		t.Fatal(legacy, err)
	}
	zero := int64(0)
	legacy.DNSRestartsObserved = &zero
	raw, err := json.Marshal(legacy)
	if err != nil || !strings.Contains(string(raw), `"dns_restarts_observed":0`) {
		t.Fatal(string(raw), err)
	}
	var roundtrip Snapshot
	if err = json.Unmarshal(raw, &roundtrip); err != nil || roundtrip.DNSRestartsObserved == nil || *roundtrip.DNSRestartsObserved != 0 {
		t.Fatal(roundtrip, err)
	}
}

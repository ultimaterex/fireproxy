package inventory

import (
	"encoding/json"
	"math"
)

// DevicePorts contains saved host.openports observations, never a scan request.
type DevicePorts struct {
	ObservedAt       *float64             `json:"observed_at,omitempty"`
	Protocols        []DevicePortProtocol `json:"protocols"`
	InvalidProtocols int                  `json:"invalid_protocols,omitempty"`
}

type DevicePortProtocol struct {
	Protocol string `json:"protocol"`
	Ports    []int  `json:"ports"`
	Omitted  int    `json:"omitted,omitempty"`
	Invalid  int    `json:"invalid,omitempty"`
}

// ParseDevicePorts allowlists only the two established protocol arrays and time.
// Absent arrays stay unknown, whereas an explicitly empty array stays empty.
func ParseDevicePorts(raw []byte) *DevicePorts {
	if len(raw) == 0 || len(raw) > 128*1024 {
		return nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return nil
	}
	out := &DevicePorts{Protocols: []DevicePortProtocol{}}
	if n, ok := portNumber(fields["lastActiveTimestamp"]); ok && n > 0 {
		out.ObservedAt = &n
	}
	have := out.ObservedAt != nil
	for _, protocol := range []string{"tcp", "udp"} {
		raw, present := fields[protocol]
		if !present {
			continue
		}
		have = true
		var ports []json.RawMessage
		if string(raw) == "null" || json.Unmarshal(raw, &ports) != nil {
			out.InvalidProtocols++
			continue
		}
		entry := DevicePortProtocol{Protocol: protocol, Ports: []int{}}
		if len(ports) > 256 {
			entry.Omitted = len(ports) - 256
			ports = ports[:256]
		}
		seen := map[int]bool{}
		for _, raw := range ports {
			n, ok := portNumber(raw)
			if !ok || n < 1 || n > 65535 || math.Trunc(n) != n {
				entry.Invalid++
				continue
			}
			if !seen[int(n)] {
				entry.Ports = append(entry.Ports, int(n))
				seen[int(n)] = true
			}
		}
		out.Protocols = append(out.Protocols, entry)
	}
	if !have {
		return nil
	}
	return out
}

func portNumber(raw json.RawMessage) (float64, bool) {
	var number json.Number
	if json.Unmarshal(raw, &number) != nil {
		return 0, false
	}
	n, err := number.Float64()
	return n, err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
}

func CloneDevicePorts(value *DevicePorts) *DevicePorts {
	if value == nil {
		return nil
	}
	out := *value
	if value.ObservedAt != nil {
		n := *value.ObservedAt
		out.ObservedAt = &n
	}
	out.Protocols = make([]DevicePortProtocol, len(value.Protocols))
	for i, protocol := range value.Protocols {
		out.Protocols[i] = protocol
		out.Protocols[i].Ports = append([]int{}, protocol.Ports...)
	}
	return &out
}

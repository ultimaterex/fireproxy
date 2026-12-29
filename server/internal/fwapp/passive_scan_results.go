package fwapp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"sort"
	"strings"
)

const maxScanTargets = 128
const maxScanFindingsPerTarget = 256

type PassiveScanHost struct {
	ID              string               `json:"id"`
	Device          string               `json:"device,omitempty"`
	ObservedAt      *float64             `json:"observed_at,omitempty"`
	FindingRecords  *int                 `json:"finding_records,omitempty"`
	Groups          []PassiveScanFinding `json:"groups"`
	FindingsOmitted int                  `json:"findings_omitted,omitempty"`
}
type PassiveScanFinding struct {
	Port     *int   `json:"port,omitempty"`
	Protocol string `json:"protocol,omitempty"`
	Service  string `json:"service,omitempty"`
	Records  int    `json:"records"`
}

// The normal init includes credential-bearing findings. Copy only typed passive
// metadata; never retain credentials, raw identities, error strings or banners.
func passiveScanHosts(taskKey string, results []json.RawMessage) ([]PassiveScanHost, int) {
	rows := []PassiveScanHost{}
	omitted := 0
	for index, raw := range results {
		if index >= maxScanTargets {
			omitted++
			continue
		}
		fields := protectionObject(raw)
		if fields == nil {
			omitted++
			continue
		}
		row := PassiveScanHost{ObservedAt: protectionTimestamp(fields["ts"]), Groups: []PassiveScanFinding{}}
		if mac, err := ParseMAC(protectionText(fields["host"])); err == nil {
			row.Device = mac
		}
		identity, _ := json.Marshal([]any{taskKey, index, row.Device, row.ObservedAt})
		hash := sha256.Sum256(identity)
		row.ID = hex.EncodeToString(hash[:])
		var findings []json.RawMessage
		if data, exists := fields["result"]; exists && string(data) != "null" && json.Unmarshal(data, &findings) == nil {
			count := len(findings)
			row.FindingRecords = &count
			groups := map[string]*PassiveScanFinding{}
			for i, raw := range findings {
				if i >= maxScanFindingsPerTarget {
					row.FindingsOmitted++
					continue
				}
				finding := protectionObject(raw)
				group := PassiveScanFinding{Protocol: protectionEnum(finding["protocol"], "tcp")}
				switch service := strings.ToLower(protectionText(finding["serviceName"])); service {
				case "ftp", "ssh", "telnet", "http", "mysql", "redis":
					group.Service = service
				}
				if port := protectionNumber(finding["port"]); port != nil && *port >= 1 && *port <= 65535 && math.Trunc(*port) == *port {
					value := int(*port)
					group.Port = &value
				}
				keyBytes, _ := json.Marshal(group)
				key := string(keyBytes)
				if existing := groups[key]; existing != nil {
					existing.Records++
				} else {
					group.Records = 1
					groups[key] = &group
				}
			}
			keys := make([]string, 0, len(groups))
			for key := range groups {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				row.Groups = append(row.Groups, *groups[key])
			}
		}
		rows = append(rows, row)
	}
	return rows, omitted
}

package fwapp

import (
	"encoding/json"
	"sort"
	"strings"
)

// Only reported WAN identities and interface labels cross the DTO boundary.
func reportedWANInventory(data []byte) ([]DDNSWAN, bool) {
	wans := []DDNSWAN{}
	available := false
	var root struct {
		Profiles json.RawMessage `json:"networkProfiles"`
	}
	_ = json.Unmarshal(data, &root)
	var profiles map[string]json.RawMessage
	if len(root.Profiles) > 0 && string(root.Profiles) != "null" && json.Unmarshal(root.Profiles, &profiles) == nil && profiles != nil && len(profiles) <= 256 {
		available = true
		seen := map[string]bool{}
		for key, raw := range profiles {
			var p struct {
				UUID string `json:"uuid"`
				Type string `json:"type"`
				Intf string `json:"intf"`
			}
			if json.Unmarshal(raw, &p) != nil {
				available = false
				break
			}
			if p.Type != "wan" {
				continue
			}
			id := p.UUID
			if id == "" {
				id = key
			}
			if id != key || !protectionScopeID.MatchString(id) || seen[id] || strings.TrimSpace(p.Intf) == "" || len(p.Intf) > 128 || strings.ContainsAny(p.Intf, "\r\n\x00") {
				available = false
				break
			}
			seen[id] = true
			wans = append(wans, DDNSWAN{ID: id, Name: p.Intf})
		}
	}
	if !available {
		wans = []DDNSWAN{}
	}
	sort.Slice(wans, func(i, j int) bool { return wans[i].ID < wans[j].ID })

	return wans, available
}

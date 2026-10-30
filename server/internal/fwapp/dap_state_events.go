package fwapp

import (
	"encoding/json"
	"sort"
	"strings"
)

// DAPStateEvents aggregates only source-reported latest event labels, not a
// complete device population or proof of current processing or enforcement.
type DAPStateEvents struct {
	Reported      int `json:"reported"`
	Optimizing    int `json:"optimizing"`
	Learning      int `json:"learning"`
	Disabled      int `json:"disabled"`
	NotApplicable int `json:"not_applicable"`
	Unknown       int `json:"unknown"`
	Omitted       int `json:"omitted"`
}

func parseDAPStateEvents(raw json.RawMessage) *DAPStateEvents {
	root := protectionObject(raw)
	if root == nil {
		return nil
	}
	keys := make([]string, 0)
	for k := range root {
		if strings.HasPrefix(k, "dap_state:") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	out := &DAPStateEvents{}
	for i, k := range keys {
		if i >= 2048 {
			out.Omitted++
			continue
		}
		mac, err := ParseMAC(strings.TrimPrefix(k, "dap_state:"))
		if err != nil || mac == "" || !strings.EqualFold(mac, strings.TrimPrefix(k, "dap_state:")) {
			out.Omitted++
			continue
		}
		row := protectionObject(root[k])
		labels := protectionObject(row["labels"])
		if row == nil || protectionText(row["state_type"]) != "dap_state" || labels == nil {
			out.Omitted++
			continue
		}
		out.Reported++
		switch protectionText(labels["state"]) {
		case "optimizing":
			out.Optimizing++
		case "learning":
			out.Learning++
		case "disabled":
			out.Disabled++
		case "not_applicable":
			out.NotApplicable++
		default:
			out.Unknown++
		}
	}
	return out
}

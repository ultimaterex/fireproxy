package inventory

import (
	"encoding/json"
	"math"
)

type dapJSON struct {
	Updated               json.RawMessage `json:"lastUpdated"`
	State                 string          `json:"state"`
	Reason                string          `json:"reason"`
	LearnedCount          *int64          `json:"learnedCount"`
	AllowedDomains        json.RawMessage `json:"allowedDomains"`
	AllowedIPs            json.RawMessage `json:"allowedIPs"`
	AllowedICMPs          json.RawMessage `json:"allowedICMPs"`
	AllowedHashsets       json.RawMessage `json:"allowedHashsets"`
	AllowedCloudDomains   json.RawMessage `json:"allowedCloudDomains"`
	AllowedKnockDomains   json.RawMessage `json:"allowedKnockDomains"`
	AllowedKnockIPs       json.RawMessage `json:"allowedKnockIPs"`
	DomainsAllowedByRules json.RawMessage `json:"domainsAllowedByRules"`
	IPsAllowedByRules     json.RawMessage `json:"ipsAllowedByRules"`
	DomainsBlockedByRules json.RawMessage `json:"domainsBlockedByRules"`
	IPsBlockedByRules     json.RawMessage `json:"ipsBlockedByRules"`
}

// ParseDAP retains reported policy counts and timestamps without requesting DAP analysis.
func ParseDAP(raw []byte) *DAP {
	if len(raw) == 0 || raw[0] != '{' {
		return nil
	}
	var v dapJSON
	if json.Unmarshal(raw, &v) != nil || v.State == "" {
		return nil
	}
	trusted := countJSONArr(
		v.AllowedDomains, v.AllowedIPs, v.AllowedICMPs, v.AllowedHashsets,
		v.AllowedCloudDomains, v.AllowedKnockDomains, v.AllowedKnockIPs,
	)
	if trusted == 0 {
		trusted = countJSONArr(v.DomainsAllowedByRules, v.IPsAllowedByRules)
	}
	learned := int64(0)
	if v.LearnedCount != nil {
		learned = *v.LearnedCount
	}
	var updated *float64
	var number json.Number
	if json.Unmarshal(v.Updated, &number) == nil {
		if value, err := number.Float64(); err == nil && value > 0 && !math.IsInf(value, 0) && !math.IsNaN(value) {
			updated = &value
		}
	}
	return &DAP{
		UpdatedAt: updated,
		CountCoverage: map[string]bool{
			"learned": v.LearnedCount != nil,
			"trusted": hasJSONArray(v.AllowedDomains, v.AllowedIPs, v.AllowedICMPs, v.AllowedHashsets, v.AllowedCloudDomains, v.AllowedKnockDomains, v.AllowedKnockIPs, v.DomainsAllowedByRules, v.IPsAllowedByRules),
			"blocked": hasJSONArray(v.DomainsBlockedByRules, v.IPsBlockedByRules),
		},
		Status:  v.State,
		Reason:  v.Reason,
		Learned: learned,
		Trusted: trusted,
		Blocked: countJSONArr(v.DomainsBlockedByRules, v.IPsBlockedByRules),
	}
}

func hasJSONArray(raws ...json.RawMessage) bool {
	for _, raw := range raws {
		var values []json.RawMessage
		if len(raw) > 0 && raw[0] == '[' && json.Unmarshal(raw, &values) == nil {
			return true
		}
	}
	return false
}

func countJSONArr(raws ...json.RawMessage) int64 {
	var n int64
	for _, raw := range raws {
		if len(raw) == 0 || raw[0] != '[' {
			continue
		}
		var arr []json.RawMessage
		if json.Unmarshal(raw, &arr) == nil {
			n += int64(len(arr))
		}
	}
	return n
}

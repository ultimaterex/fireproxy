package fwapp

import (
	"encoding/json"
	"strings"
)

// ProtectInputs are independent stored/runtime observations, not a synthesized
// engine mode, cloud ownership check or feature-entitlement result.
type ProtectInputs struct {
	DNSRuntimeEnabled      *bool `json:"dns_runtime_enabled,omitempty"`
	DNSStrictPolicy        *bool `json:"dns_strict_policy,omitempty"`
	MSPAssociationReported *bool `json:"msp_association_reported,omitempty"`
}

func parseProtectInputs(root, policy, runtime, dynamic map[string]json.RawMessage) *ProtectInputs {
	out := &ProtectInputs{DNSRuntimeEnabled: protectionRuntimeFeature(runtime, dynamic, "dns_proxy"), DNSStrictPolicy: protectionBool(protectionObject(policy["dns_proxy"])["strict"])}
	business := protectionObject(root["guardianBiz"])
	if protectionText(business["type"]) == "msp" {
		var id string
		stringID := json.Unmarshal(business["id"], &id) == nil && strings.TrimSpace(id) != ""
		numericID := adBlockCount(business["id"])
		if stringID || numericID != nil && *numericID > 0 {
			reported := true
			out.MSPAssociationReported = &reported
		}
	}
	if out.DNSRuntimeEnabled == nil && out.DNSStrictPolicy == nil && out.MSPAssociationReported == nil {
		return nil
	}
	return out
}

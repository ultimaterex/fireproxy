package fwapp

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// DDNSView contains reported name and explicit configuration only. WAN public
// addresses are deliberately excluded: they do not establish published DNS.
type DDNSView struct {
	Hostname    string       `json:"hostname,omitempty"`
	Enabled     *bool        `json:"enabled,omitempty"`
	IPv4Enabled *bool        `json:"ipv4_enabled,omitempty"`
	IPv6Enabled *bool        `json:"ipv6_enabled,omitempty"`
	WANBinding  *DDNSBinding `json:"wan_binding,omitempty"`
}

// DDNSBinding is configured selection, not observed routing or publication.
// Only a selector resolved against the reported inventory exposes its identity.
type DDNSBinding struct {
	Mode            string   `json:"mode"`
	WAN             *DDNSWAN `json:"wan,omitempty"`
	AddressOverride bool     `json:"address_override"`
}
type DDNSResponse struct {
	DDNS        *DDNSView `json:"ddns"`
	RefreshedAt string    `json:"refreshed_at,omitempty"`
}

func ParseDDNS(data []byte) *DDNSView {
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil || root == nil {
		return nil
	}
	policy := servicesObject(root["policy"])
	config := servicesObject(policy["ddns"])
	_, haveName := root["ddns"]
	_, haveConfig := policy["ddns"]
	if !haveName && !haveConfig {
		return nil
	}
	view := &DDNSView{Enabled: servicesBool(config["state"]), IPv4Enabled: servicesBool(config["v4Enabled"]), IPv6Enabled: servicesBool(config["v6Enabled"])}
	var name string
	if json.Unmarshal(root["ddns"], &name) == nil && validDDNSHostname(name) {
		view.Hostname = strings.ToLower(strings.TrimSuffix(name, "."))
	}
	if state, err := parseDDNSConfig(data); err == nil {
		binding := &DDNSBinding{Mode: state.view.WANMode, AddressOverride: state.view.AddressOverride}
		if state.view.WANMode == "wan" {
			for _, wan := range state.view.WANs {
				if wan.ID == state.view.WANID {
					value := wan
					binding.WAN = &value
				}
			}
		}
		view.WANBinding = binding
	}
	return view
}

var ddnsLabel = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

func validDDNSHostname(value string) bool {
	value = strings.TrimSuffix(value, ".")
	if len(value) == 0 || len(value) > 253 || !strings.Contains(value, ".") {
		return false
	}
	for _, label := range strings.Split(value, ".") {
		if !ddnsLabel.MatchString(label) {
			return false
		}
	}
	return true
}
func (s *Service) ListDDNS(ctx context.Context) (DDNSResponse, error) {
	snap, at, err := s.networkSettingsSnapshot(ctx)
	if err != nil {
		return DDNSResponse{}, err
	}
	return DDNSResponse{DDNS: cloneDDNSView(snap.DDNS), RefreshedAt: at.UTC().Format(time.RFC3339)}, nil
}
func cloneDDNSView(in *DDNSView) *DDNSView {
	if in == nil {
		return nil
	}
	out := *in
	out.Enabled = servicesCloneBool(in.Enabled)
	out.IPv4Enabled = servicesCloneBool(in.IPv4Enabled)
	out.IPv6Enabled = servicesCloneBool(in.IPv6Enabled)
	if in.WANBinding != nil {
		binding := *in.WANBinding
		if in.WANBinding.WAN != nil {
			wan := *in.WANBinding.WAN
			binding.WAN = &wan
		}
		out.WANBinding = &binding
	}
	return &out
}

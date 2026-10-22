package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// NetworkServicesView is a read-only, allowlisted init snapshot. Feature gates
// and reported global policy are separate; neither proves effective client scope.
type NetworkServicesView struct {
	DoH                    ServiceObservation `json:"doh"`
	Unbound                ServiceObservation `json:"unbound"`
	NTP                    ServiceObservation `json:"ntp"`
	RADIUS                 ServiceObservation `json:"radius"`
	SelectedResolvers      []string           `json:"selected_resolvers"`
	AvailableResolvers     []string           `json:"available_resolvers"`
	WithheldResolverLabels int                `json:"withheld_resolver_labels,omitempty"`
	CustomResolverCount    *int               `json:"custom_resolver_count,omitempty"`
	DoHKillSwitch          *bool              `json:"doh_kill_switch,omitempty"`
	UnboundKillSwitch      *bool              `json:"unbound_kill_switch,omitempty"`
	UnboundVPNClient       *bool              `json:"unbound_vpn_client,omitempty"`
	NTPServerAvailable     *bool              `json:"ntp_server_available,omitempty"`
	NTPNetworks            []NTPNetworkScope  `json:"ntp_networks"`
	NTPNetworksOmitted     int                `json:"ntp_networks_omitted,omitempty"`
	RADIUSClientEntries    *int               `json:"radius_client_entries,omitempty"`
	RADIUSUserEntries      *int               `json:"radius_user_entries,omitempty"`
}

type NTPNetworkScope struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	State string `json:"state"`
}

type ServiceObservation struct {
	FeatureEnabled *bool `json:"feature_enabled,omitempty"`
	GlobalPolicy   *bool `json:"global_policy,omitempty"`
}

type NetworkServicesResponse struct {
	Services    *NetworkServicesView `json:"services"`
	RefreshedAt string               `json:"refreshed_at,omitempty"`
}

// ParseNetworkServices never forwards resolver URLs/stamps, RADIUS users,
// passwords, shared secrets, certificate payloads or arbitrary policy values.
func ParseNetworkServices(data []byte) *NetworkServicesView {
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil || root == nil {
		return nil
	}
	present := false
	for _, key := range []string{"runtimeFeatures", "runtimeDynamicFeatures", "dohConfig", "unboundConfig", "extension", "policy", "networkProfiles"} {
		if raw, ok := root[key]; ok && string(raw) != "null" {
			present = true
			break
		}
	}
	if !present {
		return nil
	}
	runtime := servicesObject(root["runtimeFeatures"])
	dynamic := servicesObject(root["runtimeDynamicFeatures"])
	policy := servicesObject(root["policy"])
	feature := func(key string) *bool {
		if b := servicesBool(runtime[key]); b != nil {
			return b
		}
		var s string
		if json.Unmarshal(dynamic[key], &s) == nil && (s == "0" || s == "1") {
			v := s == "1"
			return &v
		}
		return nil
	}
	observation := func(key string) ServiceObservation {
		return ServiceObservation{FeatureEnabled: feature(key), GlobalPolicy: servicesPolicyBool(policy[key])}
	}
	view := &NetworkServicesView{DoH: observation("doh"), Unbound: observation("unbound"), NTP: observation("ntp_redirect"), RADIUS: observation("freeradius_server")}
	view.NTPNetworks, view.NTPNetworksOmitted = servicesNTPNetworks(root["networkProfiles"])
	doh := servicesObject(root["dohConfig"])
	view.SelectedResolvers, view.WithheldResolverLabels = servicesResolverLabels(doh["selectedServers"])
	view.AvailableResolvers, _ = servicesResolverLabels(doh["allServers"])
	view.CustomResolverCount = servicesArrayCount(doh["customizedServers"])
	view.DoHKillSwitch = servicesBool(doh["killSwitch"])
	unbound := servicesObject(root["unboundConfig"])
	view.UnboundKillSwitch = servicesBool(unbound["killSwitch"])
	vpn := servicesObject(unbound["vpnClient"])
	view.UnboundVPNClient = servicesBool(vpn["state"])
	extension := servicesObject(root["extension"])
	ntp := servicesObject(extension["ntp"])
	var state int
	if json.Unmarshal(ntp["localServerStatus"], &state) == nil && string(ntp["localServerStatus"]) != "null" && (state == 0 || state == 1) {
		v := state == 1
		view.NTPServerAvailable = &v
	}
	// These are configured entries in the global policy, not connected clients,
	// distinct users, scoped tag users, runtime health or effective enforcement.
	radius := servicesObject(policy["freeradius_server"])
	radius = servicesObject(radius["radius"])
	view.RADIUSClientEntries = servicesArrayCount(radius["clients"])
	view.RADIUSUserEntries = servicesArrayCount(radius["users"])
	return view
}

func (s *Service) ListNetworkServices(ctx context.Context) (NetworkServicesResponse, error) {
	snap, at, err := s.networkSettingsSnapshot(ctx)
	if err != nil {
		return NetworkServicesResponse{}, err
	}
	return NetworkServicesResponse{Services: cloneNetworkServicesView(snap.Services), RefreshedAt: at.UTC().Format(time.RFC3339)}, nil
}

func (s *Service) networkSettingsSnapshot(ctx context.Context) (ObservatorySnapshot, time.Time, error) {
	if !s.secretsReady() {
		return ObservatorySnapshot{}, time.Time{}, fmt.Errorf("control unavailable")
	}
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	if err := s.EnsureInit(ctx); err != nil {
		return ObservatorySnapshot{}, time.Time{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	creds, paired, err := s.vault.Load()
	if err != nil {
		return ObservatorySnapshot{}, time.Time{}, err
	}
	if !paired || creds.SymKey == "" || generation != s.pairGeneration {
		return ObservatorySnapshot{}, time.Time{}, ErrNotPaired
	}
	snap, at, ok := s.obsCache.Get()
	if !ok {
		return ObservatorySnapshot{}, time.Time{}, fmt.Errorf("settings snapshot unavailable")
	}
	return snap, at, nil
}

func cloneNetworkServicesView(in *NetworkServicesView) *NetworkServicesView {
	if in == nil {
		return nil
	}
	out := *in
	cloneObservation := func(v ServiceObservation) ServiceObservation {
		return ServiceObservation{FeatureEnabled: servicesCloneBool(v.FeatureEnabled), GlobalPolicy: servicesCloneBool(v.GlobalPolicy)}
	}
	out.DoH = cloneObservation(in.DoH)
	out.Unbound = cloneObservation(in.Unbound)
	out.NTP = cloneObservation(in.NTP)
	out.RADIUS = cloneObservation(in.RADIUS)
	out.SelectedResolvers = servicesCloneStrings(in.SelectedResolvers)
	out.AvailableResolvers = servicesCloneStrings(in.AvailableResolvers)
	out.CustomResolverCount = servicesCloneInt(in.CustomResolverCount)
	out.RADIUSClientEntries = servicesCloneInt(in.RADIUSClientEntries)
	out.RADIUSUserEntries = servicesCloneInt(in.RADIUSUserEntries)
	out.DoHKillSwitch = servicesCloneBool(in.DoHKillSwitch)
	out.UnboundKillSwitch = servicesCloneBool(in.UnboundKillSwitch)
	out.UnboundVPNClient = servicesCloneBool(in.UnboundVPNClient)
	out.NTPServerAvailable = servicesCloneBool(in.NTPServerAvailable)
	if in.NTPNetworks != nil {
		out.NTPNetworks = append([]NTPNetworkScope{}, in.NTPNetworks...)
	}
	return &out
}

// NTPRedirectPlugin only accepts NetworkProfile overrides. Its base plugin maps
// true to positive, false to neutral/reset, and null to negative. Do not reuse
// a generic boolean policy parser: false does not mean explicit exclusion.
func servicesNTPNetworks(raw json.RawMessage) ([]NTPNetworkScope, int) {
	var profiles map[string]json.RawMessage
	if json.Unmarshal(raw, &profiles) != nil || profiles == nil {
		return nil, 0
	}
	ids := make([]string, 0, len(profiles))
	for id := range profiles {
		if protectionScopeID.MatchString(id) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	omitted := 0
	if len(ids) > 512 {
		omitted = len(ids) - 512
		ids = ids[:512]
	}
	rows := make([]NTPNetworkScope, 0, len(ids))
	for _, id := range ids {
		profile := servicesObject(profiles[id])
		label := protectionText(profile["name"])
		if strings.TrimSpace(label) == "" {
			label = protectionText(profile["intf"])
		}
		if strings.TrimSpace(label) == "" {
			label = id
		}
		state := "unknown"
		if policy := servicesObject(profile["policy"]); policy != nil {
			value, exists := policy["ntp_redirect"]
			state = "unset"
			if exists {
				state = "unknown"
				// Both legacy scalars and explicit state objects are reported.
				if object := servicesObject(value); object != nil {
					value = object["state"]
				}
				if strings.TrimSpace(string(value)) == "null" {
					state = "exclude"
				} else if enabled := servicesBool(value); enabled != nil {
					state = "inherit"
					if *enabled {
						state = "on"
					}
				}
			}
		}
		rows = append(rows, NTPNetworkScope{ID: id, Label: boundedEventText(label), State: state})
	}
	return rows, omitted
}

func servicesObject(raw json.RawMessage) map[string]json.RawMessage {
	var m map[string]json.RawMessage
	_ = json.Unmarshal(raw, &m)
	return m
}
func servicesBool(raw json.RawMessage) *bool {
	var b bool
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" || json.Unmarshal(raw, &b) != nil {
		return nil
	}
	return &b
}
func servicesPolicyBool(raw json.RawMessage) *bool {
	if b := servicesBool(raw); b != nil {
		return b
	}
	return servicesBool(servicesObject(raw)["state"])
}
func servicesArrayCount(raw json.RawMessage) *int {
	var rows []json.RawMessage
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" || json.Unmarshal(raw, &rows) != nil {
		return nil
	}
	n := len(rows)
	return &n
}

var servicesResolverLabel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._ -]{0,95}$`)

func servicesResolverLabels(raw json.RawMessage) ([]string, int) {
	var rows []json.RawMessage
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" || json.Unmarshal(raw, &rows) != nil {
		return nil, 0
	}
	result := []string{}
	seen := map[string]bool{}
	withheld := 0
	for _, row := range rows {
		var label string
		if json.Unmarshal(row, &label) != nil || !servicesResolverLabel.MatchString(label) {
			withheld++
			continue
		}
		if !seen[label] {
			result = append(result, label)
			seen[label] = true
		}
	}
	return result, withheld
}
func servicesCloneBool(in *bool) *bool {
	if in == nil {
		return nil
	}
	v := *in
	return &v
}
func servicesCloneInt(in *int) *int {
	if in == nil {
		return nil
	}
	v := *in
	return &v
}
func servicesCloneStrings(in []string) []string {
	if in == nil {
		return nil
	}
	return append([]string{}, in...)
}

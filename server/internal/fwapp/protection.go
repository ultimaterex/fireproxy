package fwapp

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ProtectionView contains allowlisted configuration and passive scan metadata from init.
// It does not assert effective protection, enforcement, MSP entitlement or scan coverage.
type ProtectionView struct {
	BootComplete       *bool             `json:"boot_complete,omitempty"`
	DAPStateEvents     *DAPStateEvents   `json:"dap_state_events,omitempty"`
	RouterBridgeSTP    *RouterBridgeSTP  `json:"router_bridge_stp,omitempty"`
	RecentBlockStats   *RecentBlockStats `json:"recent_block_stats,omitempty"`
	MSPReported        *MSPReported      `json:"msp_reported,omitempty"`
	ProtectInputs      *ProtectInputs    `json:"protect_inputs,omitempty"`
	AdBlockStats       *AdBlockStats     `json:"adblock_stats,omitempty"`
	DAPRuntimeEnabled  *bool             `json:"dap_runtime_enabled,omitempty"`
	ExternalScan       *ExternalScanView `json:"external_scan,omitempty"`
	Queue              *QueuePosture     `json:"queue,omitempty"`
	Controls           []ControlPosture  `json:"controls"`
	SafeSearch         []SearchPlatform  `json:"safe_search,omitempty"`
	AdBlockMode        string            `json:"adblock_mode,omitempty"`
	FamilyMode         string            `json:"family_mode,omitempty"`
	ActiveProtectRules *int              `json:"active_protect_rules,omitempty"`
	CountryRules       []CountryBlock    `json:"country_rules,omitempty"`
	Scan               *PassiveScan      `json:"scan,omitempty"`
}
type QueuePosture struct {
	Enabled       *bool      `json:"enabled,omitempty"`
	Mode          string     `json:"mode,omitempty"`
	Discipline    string     `json:"discipline,omitempty"`
	DefaultRules  *bool      `json:"default_rules,omitempty"`
	DSCPOverride  *bool      `json:"dscp_override,omitempty"`
	UploadMbps    *float64   `json:"upload_mbps,omitempty"`
	DownloadMbps  *float64   `json:"download_mbps,omitempty"`
	ReportedRules *int       `json:"reported_rules,omitempty"`
	WANs          []QueueWAN `json:"wans,omitempty"`
	WANsOmitted   int        `json:"wans_omitted,omitempty"`
}
type QueueWAN struct {
	ID              string   `json:"id"`
	UploadEnabled   *bool    `json:"upload_enabled,omitempty"`
	DownloadEnabled *bool    `json:"download_enabled,omitempty"`
	UploadMbps      *float64 `json:"upload_mbps,omitempty"`
	DownloadMbps    *float64 `json:"download_mbps,omitempty"`
}
type ControlPosture struct {
	ID             string `json:"id"`
	Label          string `json:"label"`
	RuntimeEnabled *bool  `json:"runtime_enabled,omitempty"`
	SystemPolicy   *bool  `json:"system_policy,omitempty"`
}
type SearchPlatform struct {
	ID   string `json:"id"`
	Mode string `json:"mode,omitempty"`
}
type CountryBlock struct {
	Country string `json:"country"`
	RuleID  string `json:"rule_id,omitempty"`
}
type PassiveScan struct {
	LastCompleted *float64         `json:"last_completed,omitempty"`
	Latest        *PassiveScanTask `json:"latest,omitempty"`
}
type PassiveScanTask struct {
	ResultRows     *[]PassiveScanHost `json:"result_rows,omitempty"`
	ResultsOmitted int                `json:"results_omitted,omitempty"`
	State          string             `json:"state,omitempty"`
	Started        *float64           `json:"started,omitempty"`
	Ended          *float64           `json:"ended,omitempty"`
	ReportedHosts  *int               `json:"reported_hosts,omitempty"`
	PendingHosts   *int               `json:"pending_hosts,omitempty"`
	Findings       *int               `json:"findings,omitempty"`
	Truncated      *bool              `json:"truncated,omitempty"`
}
type ProtectionEnvelope struct {
	Status      Status          `json:"status"`
	Snapshot    *ProtectionView `json:"snapshot,omitempty"`
	RefreshedAt string          `json:"refreshed_at,omitempty"`
}

func (s *Service) GetProtection(ctx context.Context) (ProtectionEnvelope, error) {
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	out := ProtectionEnvelope{Status: s.Status()}
	if !out.Status.Paired {
		return out, nil
	}
	if err := s.EnsureInit(ctx); err != nil {
		return out, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.pairGeneration {
		return ProtectionEnvelope{}, ErrNotPaired
	}
	snap, at, ok := s.obsCache.Get()
	if !ok {
		return out, nil
	}
	out.Snapshot = snap.Protection
	out.RefreshedAt = at.UTC().Format(time.RFC3339)
	return out, nil
}

func parseProtectionInit(data []byte) *ProtectionView {
	root := protectionObject(data)
	if root == nil {
		return nil
	}
	_, havePolicy := root["policy"]
	_, haveRuntime := root["runtimeFeatures"]
	_, haveDynamic := root["runtimeDynamicFeatures"]
	_, haveSearch := root["safeSearchConfig"]
	_, haveScan := root["weakPasswordScanResult"]
	_, haveExternalScan := root["extScan"]
	_, haveRules := root["policyRules"]
	stats := parseAdBlockStats(protectionObject(root["extension"])["adblockStats"])
	_, haveGuardian := root["guardianBiz"]
	msp := parseMSPReported(root["mspData"])
	blockStats := parseRecentBlockStats(root["recentBlockStats"])
	stp := parseRouterBridgeSTP(root["stpStatus"])
	dapEvents := parseDAPStateEvents(root["latestAllStateEvents"])
	bootComplete := protectionBool(root["bootingComplete"])
	if !havePolicy && !haveRuntime && !haveDynamic && !haveSearch && !haveScan && !haveExternalScan && !haveRules && stats == nil && !haveGuardian && msp == nil && blockStats == nil && stp == nil && dapEvents == nil && bootComplete == nil {
		return nil
	}
	policy := protectionObject(root["policy"])
	runtime := protectionObject(root["runtimeFeatures"])
	dynamic := protectionObject(root["runtimeDynamicFeatures"])
	out := &ProtectionView{Controls: []ControlPosture{}, ExternalScan: parseExternalScan(root["extScan"]), DAPRuntimeEnabled: protectionRuntimeFeature(runtime, dynamic, "dap")}
	out.AdBlockStats = stats
	out.MSPReported = msp
	out.RecentBlockStats = blockStats
	out.RouterBridgeSTP = stp
	out.DAPStateEvents = dapEvents
	out.BootComplete = bootComplete
	out.ProtectInputs = parseProtectInputs(root, policy, runtime, dynamic)
	for _, meta := range []struct{ id, label, policy string }{{"adblock", "Ad block", "adblock"}, {"safe_search", "Safe search", "safeSearch"}, {"family_protect", "Family protect", "family"}} {
		enabled := protectionRuntimeFeature(runtime, dynamic, meta.id)
		systemPolicy := policy[meta.policy]
		if meta.id == "safe_search" {
			// SafeSearchPlugin stores its policy as {state: ...}; the runtime
			// feature flag is independent of this explicit system setting.
			if config := protectionObject(systemPolicy); config != nil {
				systemPolicy = config["state"]
			}
		}
		out.Controls = append(out.Controls, ControlPosture{ID: meta.id, Label: meta.label, RuntimeEnabled: enabled, SystemPolicy: protectionBool(systemPolicy)})
	}
	if raw, ok := policy["qos"]; ok && string(raw) != "null" {
		q := protectionObject(raw)
		queue := &QueuePosture{Enabled: protectionBool(raw)}
		if q != nil {
			queue.Enabled = protectionBool(q["state"])
			queue.Mode = protectionEnum(q["mode"], "adaptive", "static")
			queue.Discipline = protectionEnum(q["qdisc"], "fq_codel", "cake")
			queue.DefaultRules = protectionBool(q["enableDefaultQosRules"])
			queue.DSCPOverride = protectionBool(q["enableDscpOverride"])
		}
		app := protectionObject(policy["app"])
		bandwidth := protectionObject(app["bandwidth"])
		queue.UploadMbps = protectionNumber(bandwidth["upload"])
		queue.DownloadMbps = protectionNumber(bandwidth["download"])
		qosWANs := protectionObject(q["wanConfs"])
		bandwidthWANs := protectionObject(bandwidth["wanConfs"])
		ids := map[string]bool{}
		for id := range qosWANs {
			ids[id] = true
		}
		for id := range bandwidthWANs {
			ids[id] = true
		}
		ordered := make([]string, 0, len(ids))
		for id := range ids {
			ordered = append(ordered, id)
		}
		sort.Strings(ordered)
		if len(ordered) > 64 {
			queue.WANsOmitted = len(ordered) - 64
			ordered = ordered[:64]
		}
		for _, id := range ordered {
			qos := protectionObject(qosWANs[id])
			bw := protectionObject(bandwidthWANs[id])
			queue.WANs = append(queue.WANs, QueueWAN{ID: boundedEventText(id), UploadEnabled: protectionBool(qos["upload"]), DownloadEnabled: protectionBool(qos["download"]), UploadMbps: protectionNumber(bw["upload"]), DownloadMbps: protectionNumber(bw["download"])})
		}
		out.Queue = queue
	}
	search := protectionObject(root["safeSearchConfig"])
	for _, id := range []string{"google", "bing", "duckduckgo", "youtube", "brave", "startpage"} {
		if raw, ok := search[id]; ok {
			out.SafeSearch = append(out.SafeSearch, SearchPlatform{ID: id, Mode: protectionEnum(raw, "on", "off", "strict", "moderate")})
		}
	}
	adblock := protectionObject(policy["adblock_ext"])
	adConfig := protectionObject(adblock["userconfig"])
	if mode := protectionEnum(adConfig["ads-adv"], "on", "off"); mode == "on" {
		out.AdBlockMode = "strict"
	} else if mode == "off" {
		out.AdBlockMode = "default"
	}
	app := protectionObject(policy["app"])
	family := protectionObject(app["family"])
	out.FamilyMode = protectionEnum(family["mode"], "native", "cloud")
	var rules []json.RawMessage
	if raw, ok := root["policyRules"]; ok && string(raw) != "null" && json.Unmarshal(raw, &rules) == nil {
		ap, qos := 0, 0
		for _, raw := range rules {
			r := protectionObject(raw)
			typ := protectionText(r["type"])
			action := protectionText(r["action"])
			target := protectionText(r["target"])
			if typ == "category" && action == "block" && target == "default_c" {
				ap++
			}
			if action == "qos" {
				qos++
			}
			if typ == "country" && action == "block" && len(target) == 2 {
				country := strings.ToUpper(target)
				if country[0] >= 'A' && country[0] <= 'Z' && country[1] >= 'A' && country[1] <= 'Z' {
					out.CountryRules = append(out.CountryRules, CountryBlock{Country: country, RuleID: protectionText(r["pid"])})
				}
			}
		}
		out.ActiveProtectRules = &ap
		if out.Queue != nil {
			out.Queue.ReportedRules = &qos
		}
	}
	if raw, ok := root["weakPasswordScanResult"]; ok && string(raw) != "null" {
		out.Scan = parsePassiveScan(raw)
	}
	return out
}

func parsePassiveScan(raw json.RawMessage) *PassiveScan {
	root := protectionObject(raw)
	if root == nil {
		return nil
	}
	out := &PassiveScan{LastCompleted: protectionTimestamp(root["lastCompletedScanTs"])}
	tasks := protectionObject(root["tasks"])
	keys := make([]string, 0, len(tasks))
	for key := range tasks {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	latest := -1.0
	for _, key := range keys {
		task := protectionObject(tasks[key])
		if task == nil {
			continue
		}
		started := protectionTimestamp(task["ts"])
		stamp := 0.0
		if started != nil {
			stamp = *started
		}
		if stamp < latest {
			continue
		}
		latest = stamp
		latestTask := &PassiveScanTask{State: protectionEnum(task["state"], "queued", "scanning", "complete", "stopped"), Started: started, Ended: protectionTimestamp(task["ets"]), Truncated: protectionBool(task["overlimit"])}
		if pending, ok := task["pendingHosts"]; ok && string(pending) != "null" {
			if object := protectionObject(pending); object != nil {
				n := len(object)
				latestTask.PendingHosts = &n
			}
		}
		var results []json.RawMessage
		if raw, ok := task["results"]; ok && string(raw) != "null" && json.Unmarshal(raw, &results) == nil {
			n := len(results)
			latestTask.ReportedHosts = &n
			// Init may reuse the literal "latest" task key. Include task time so
			// a new scan cannot reuse a result URL when a target time is absent.
			identity, _ := json.Marshal([]any{key, started})
			rows, omitted := passiveScanHosts(string(identity), results)
			latestTask.ResultRows = &rows
			latestTask.ResultsOmitted = omitted
			findings := 0
			known := true
			for _, raw := range results {
				result := protectionObject(raw)
				var records []json.RawMessage
				if data, ok := result["result"]; !ok || string(data) == "null" || json.Unmarshal(data, &records) != nil {
					known = false
					continue
				}
				findings += len(records)
			}
			if known {
				latestTask.Findings = &findings
			}
		}
		out.Latest = latestTask
	}
	return out
}

func protectionObject(raw json.RawMessage) map[string]json.RawMessage {
	var out map[string]json.RawMessage
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}
func protectionText(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return boundedEventText(value)
}
func protectionEnum(raw json.RawMessage, allowed ...string) string {
	value := protectionText(raw)
	for _, item := range allowed {
		if value == item {
			return value
		}
	}
	return ""
}
func protectionBool(raw json.RawMessage) *bool {
	if string(raw) != "true" && string(raw) != "false" {
		return nil
	}
	var value bool
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	return &value
}

func protectionRuntimeFeature(runtime, dynamic map[string]json.RawMessage, id string) *bool {
	if enabled := protectionBool(runtime[id]); enabled != nil {
		return enabled
	}
	var mode string
	if json.Unmarshal(dynamic[id], &mode) == nil && (mode == "0" || mode == "1") {
		value := mode == "1"
		return &value
	}
	return nil
}
func protectionNumber(raw json.RawMessage) *float64 {
	var value float64
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if len(raw) > 0 && raw[0] == '"' {
		var text string
		if json.Unmarshal(raw, &text) != nil || strings.TrimSpace(text) == "" {
			return nil
		}
		n, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return nil
		}
		value = n
	} else if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	if value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return nil
	}
	return &value
}
func protectionTimestamp(raw json.RawMessage) *float64 {
	n := protectionNumber(raw)
	if n == nil || *n <= 0 || *n >= 253402300800 {
		return nil
	}
	return n
}

// All fields have already passed the allowlist; JSON cloning preserves optional/zero fields.
func cloneProtectionView(in *ProtectionView) *ProtectionView {
	if in == nil {
		return nil
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return nil
	}
	var out ProtectionView
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return &out
}

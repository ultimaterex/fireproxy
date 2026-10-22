package fwapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const flowReadLimit = 500

var flowDeviceMAC = regexp.MustCompile(`(?i)^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)

type FlowQuery struct {
	Scope   string
	Outcome string
	Device  string
	Begin   int64
	End     int64
}

// FlowRecord is a minimal view of a returned recent-flow record. Byte directions
// are relative to DeviceIP, as normalized by the installed upstream FlowTool.
// Audit observations can have no byte counters; absence is never converted to zero.
type FlowRecord struct {
	ID         string   `json:"id"`
	Timestamp  float64  `json:"timestamp"`
	Outcome    string   `json:"outcome"`
	Device     string   `json:"device,omitempty"`
	DeviceIP   string   `json:"device_ip,omitempty"`
	Peer       string   `json:"peer,omitempty"`
	PeerName   string   `json:"peer_name,omitempty"`
	PeerDevice string   `json:"peer_device,omitempty"`
	Protocol   string   `json:"protocol,omitempty"`
	Direction  string   `json:"direction,omitempty"`
	DevicePort *float64 `json:"device_port,omitempty"`
	PeerPort   *float64 `json:"peer_port,omitempty"`
	Upload     *float64 `json:"upload,omitempty"`
	Download   *float64 `json:"download,omitempty"`
	Count      *float64 `json:"count,omitempty"`
	Duration   *float64 `json:"duration,omitempty"`
	Rule       string   `json:"rule,omitempty"`
	Reason     string   `json:"reason,omitempty"`
}

type FlowView struct {
	Scope    string       `json:"scope"`
	Outcome  string       `json:"outcome"`
	Device   string       `json:"device,omitempty"`
	Begin    int64        `json:"begin"`
	End      int64        `json:"end"`
	Limit    int          `json:"limit"`
	Coverage string       `json:"coverage"`
	Records  []FlowRecord `json:"records"`
	Omitted  int          `json:"omitted,omitempty"`
}

func (s *Service) GetFlows(ctx context.Context, q FlowQuery) (FlowView, error) {
	view := FlowView{Scope: q.Scope, Outcome: q.Outcome, Device: q.Device, Begin: q.Begin, End: q.End, Limit: flowReadLimit, Coverage: "returned-records", Records: []FlowRecord{}}
	if (q.Scope != "network" && q.Scope != "local") || (q.Outcome != "all" && q.Outcome != "observed" && q.Outcome != "blocked") || q.Begin <= 0 || q.End <= q.Begin || q.End-q.Begin > 31*86400000 {
		return view, fmt.Errorf("invalid flow query")
	}
	if q.Device != "" && !flowDeviceMAC.MatchString(q.Device) {
		return view, fmt.Errorf("invalid device MAC")
	}
	q.Device = strings.ToUpper(q.Device)
	view.Device = q.Device
	data := map[string]any{"item": "flows", "apiVer": 3, "begin": float64(q.Begin) / 1000, "end": float64(q.End) / 1000, "count": flowReadLimit, "asc": false, "regular": q.Scope == "network" && q.Outcome != "blocked", "local": q.Scope == "local" && q.Outcome != "blocked", "audit": q.Scope == "network" && q.Outcome != "observed", "localAudit": q.Scope == "local" && q.Outcome != "observed", "dns": false, "ntp": false, "no_merge": true}
	if q.Device != "" {
		data["mac"] = q.Device
	}
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	raw, err := s.sendGet(ctx, data)
	if err != nil {
		return view, err
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return view, ErrNotPaired
	}
	body, err := unwrapCmdData(raw)
	if err != nil {
		return view, err
	}
	var response struct {
		Flows json.RawMessage `json:"flows"`
	}
	if json.Unmarshal(body, &response) != nil || len(response.Flows) == 0 || string(response.Flows) == "null" {
		return view, fmt.Errorf("flows unavailable")
	}
	var rows []json.RawMessage
	if json.Unmarshal(response.Flows, &rows) != nil {
		return view, fmt.Errorf("flows unavailable")
	}
	if len(rows) > flowReadLimit {
		rows = rows[:flowReadLimit]
	}
	seen := map[string]bool{}
	for _, row := range rows {
		record, ok := parseFlowRecord(row, q.Scope)
		if !ok || record.Timestamp*1000 < float64(q.Begin) || record.Timestamp*1000 > float64(q.End) || seen[record.ID] || (q.Device != "" && !strings.EqualFold(q.Device, record.Device)) || (q.Outcome != "all" && record.Outcome != q.Outcome) {
			view.Omitted++
			continue
		}
		seen[record.ID] = true
		view.Records = append(view.Records, record)
	}
	sort.SliceStable(view.Records, func(i, j int) bool {
		if view.Records[i].Timestamp == view.Records[j].Timestamp {
			return view.Records[i].ID < view.Records[j].ID
		}
		return view.Records[i].Timestamp > view.Records[j].Timestamp
	})
	return view, nil
}

func parseFlowRecord(raw json.RawMessage, scope string) (FlowRecord, bool) {
	var row map[string]json.RawMessage
	if json.Unmarshal(raw, &row) != nil || row == nil {
		return FlowRecord{}, false
	}
	ts := flowNumber(row["ts"])
	if ts == nil || *ts <= 0 || *ts >= 253402300800 {
		return FlowRecord{}, false
	}
	record := FlowRecord{Timestamp: *ts, Outcome: "unknown", Device: strings.ToUpper(flowText(row["device"])), DeviceIP: flowText(row["deviceIP"]), Peer: flowText(row["ip"]), PeerName: flowText(row["host"]), PeerDevice: strings.ToUpper(flowText(row["dstMac"])), Protocol: flowText(row["protocol"]), Direction: flowText(row["fd"]), Upload: flowNumber(row["upload"]), Download: flowNumber(row["download"]), DevicePort: flowPort(row["devicePort"]), PeerPort: flowPort(row["port"]), Count: flowNumber(row["count"]), Duration: flowNumber(row["duration"]), Rule: flowIdentifier(row["pid"]), Reason: flowText(row["reason"])}
	if record.PeerName == "" {
		record.PeerName = flowText(row["domain"])
	}
	switch flowText(row["ltype"]) {
	case "audit":
		record.Outcome = "blocked"
	case "flow":
		record.Outcome = "observed"
	}
	// Fingerprint the complete returned row so distinct upstream observations are
	// never collapsed because a distinguishing field was omitted from our DTO.
	// Upstream enrichment can change this fingerprint; it is not a connection ID.
	sum := sha256.Sum256(append([]byte(scope+":"), raw...))
	record.ID = hex.EncodeToString(sum[:])
	return record, true
}
func flowText(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s)
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > 512 {
		s = string(r[:512])
	}
	return s
}
func flowIdentifier(raw json.RawMessage) string {
	if s := flowText(raw); s != "" {
		return s
	}
	if n := flowNumber(raw); n != nil {
		return strconv.FormatFloat(*n, 'f', -1, 64)
	}
	return ""
}
func flowNumber(raw json.RawMessage) *float64 {
	raw = bytesTrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var number float64
	if raw[0] == '"' {
		var text string
		if json.Unmarshal(raw, &text) != nil || strings.TrimSpace(text) == "" {
			return nil
		}
		var err error
		number, err = strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil {
			return nil
		}
	} else if json.Unmarshal(raw, &number) != nil {
		return nil
	}
	if number < 0 || math.IsNaN(number) || math.IsInf(number, 0) {
		return nil
	}
	return &number
}
func flowPort(raw json.RawMessage) *float64 {
	n := flowNumber(raw)
	if n == nil || *n < 1 || *n > 65535 || math.Trunc(*n) != *n {
		return nil
	}
	return n
}

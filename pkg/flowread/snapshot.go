// Package flowread describes a frozen observation of retained global flow feeds.
// Completeness concerns the selected retained feed members, not network visibility
// or historical retention before collection. It never performs enrichment.
package flowread

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxRecords        = 10000
	MaxBytes          = 8 * 1024 * 1024
	MaxMemberBytes    = 64 * 1024
	MaxSafeNumber     = 9007199254740991
	MaxTransportBytes = 16 * 1024 * 1024
)

var (
	ErrInvalid     = errors.New("invalid snapshot query")
	ErrUnavailable = errors.New("requested global feed unavailable")
	ErrLimit       = errors.New("snapshot limit exceeded; shorten the query window")
	ErrMalformed   = errors.New("retained flow snapshot could not be normalized completely")
)

type Query struct {
	Scope   string `json:"scope"`
	Outcome string `json:"outcome"`
	Device  string `json:"device,omitempty"`
	Begin   int64  `json:"begin"`
	End     int64  `json:"end"`
}

func (q Query) Normalize(now time.Time) (Query, error) {
	if (q.Scope != "network" && q.Scope != "local") || (q.Outcome != "all" && q.Outcome != "observed" && q.Outcome != "blocked") || q.Begin <= 0 || q.End <= q.Begin || q.End-q.Begin > 24*3600000 || q.End > now.Add(time.Minute).UnixMilli() {
		return q, ErrInvalid
	}
	if q.Device != "" {
		mac := canonicalMAC(q.Device)
		if mac == "" {
			return q, ErrInvalid
		}
		q.Device = mac
	}
	return q, nil
}

type Feed struct {
	Key     string
	Outcome string
}

func Feeds(q Query) []Feed {
	var out []Feed
	if q.Outcome != "blocked" {
		key := "flow:conn:system"
		if q.Scope == "local" {
			key = "flow:local:system"
		}
		out = append(out, Feed{key, "observed"})
	}
	if q.Outcome != "observed" {
		key := "audit:drop:system"
		if q.Scope == "local" {
			key = "audit:local:drop:system"
		}
		out = append(out, Feed{key, "blocked"})
	}
	return out
}
func AllowedFeed(key string) bool {
	switch key {
	case "flow:conn:system", "flow:local:system", "audit:drop:system", "audit:local:drop:system":
		return true
	}
	return false
}

type Member struct {
	Value string
	Score float64
}
type RawFeed struct {
	Key         string
	Exists      bool
	Retained    int64
	WindowCount int64
	Oldest      *float64
	Rows        []Member
}

// AtomicReader must return all requested feed observations from one atomic read.
// Counts and rows must be captured together; pagination against live sets is not valid.
type AtomicReader interface {
	Read(context.Context, []Feed, Query) ([]RawFeed, error)
}
type Record struct {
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
type FeedCoverage struct {
	Outcome     string   `json:"outcome"`
	Retained    int64    `json:"retained"`
	WindowCount int64    `json:"window_count"`
	Oldest      *float64 `json:"oldest,omitempty"`
}
type Snapshot struct {
	Query      Query          `json:"query"`
	CapturedAt int64          `json:"captured_at"`
	Coverage   string         `json:"coverage"`
	Feeds      []FeedCoverage `json:"feeds"`
	RawCount   int            `json:"raw_count"`
	Records    []Record       `json:"records"`
}

func Capture(ctx context.Context, reader AtomicReader, q Query, now time.Time) (Snapshot, error) {
	q, err := q.Normalize(now)
	if err != nil {
		return Snapshot{}, err
	}
	if reader == nil {
		return Snapshot{}, ErrUnavailable
	}
	feeds := Feeds(q)
	raw, err := reader.Read(ctx, feeds, q)
	if err != nil {
		return Snapshot{}, err
	}
	if len(raw) != len(feeds) {
		return Snapshot{}, ErrMalformed
	}
	result := Snapshot{Query: q, CapturedAt: now.UnixMilli(), Coverage: "retained-global-feeds", Feeds: []FeedCoverage{}, Records: []Record{}}
	totalBytes := 0
	for i, source := range raw {
		if source.Key != feeds[i].Key || !source.Exists {
			return Snapshot{}, ErrUnavailable
		}
		if source.WindowCount < 0 || source.Retained < source.WindowCount || source.Retained <= 0 {
			return Snapshot{}, ErrMalformed
		}
		if source.WindowCount > MaxRecords || int64(result.RawCount)+source.WindowCount > MaxRecords {
			return Snapshot{}, ErrLimit
		}
		if int64(len(source.Rows)) != source.WindowCount {
			return Snapshot{}, ErrMalformed
		}
		if source.Oldest == nil || !finite(*source.Oldest) || *source.Oldest <= 0 {
			return Snapshot{}, ErrMalformed
		}
		result.RawCount += len(source.Rows)
		result.Feeds = append(result.Feeds, FeedCoverage{feeds[i].Outcome, source.Retained, source.WindowCount, source.Oldest})
		seen := map[string]bool{}
		for _, member := range source.Rows {
			if !utf8.ValidString(member.Value) {
				return Snapshot{}, ErrMalformed
			}
			if len(member.Value) > MaxMemberBytes {
				return Snapshot{}, ErrLimit
			}
			totalBytes += len(member.Value)
			if totalBytes > MaxBytes {
				return Snapshot{}, ErrLimit
			}
			if !finite(member.Score) || member.Score <= 0 || member.Score < float64(q.Begin)/1000 || member.Score > float64(q.End)/1000 {
				return Snapshot{}, ErrMalformed
			}
			row, err := normalize(member, feeds[i], q)
			if err != nil {
				return Snapshot{}, err
			}
			if seen[row.ID] {
				return Snapshot{}, ErrMalformed
			}
			seen[row.ID] = true
			if q.Device != "" && row.Device != q.Device {
				if q.Scope == "local" && row.PeerDevice == q.Device {
					row.Device, row.PeerDevice = row.PeerDevice, row.Device
					row.DeviceIP, row.Peer = row.Peer, row.DeviceIP
					row.DevicePort, row.PeerPort = row.PeerPort, row.DevicePort
					row.Upload, row.Download = row.Download, row.Upload
					if row.Direction == "in" {
						row.Direction = "out"
					} else if row.Direction == "out" {
						row.Direction = "in"
					}
				} else {
					// Unknown ownership cannot safely be excluded from a device snapshot.
					if row.Device == "" || q.Scope == "local" && row.PeerDevice == "" {
						return Snapshot{}, ErrMalformed
					}
					continue
				}
			}
			result.Records = append(result.Records, row)
		}
	}
	sort.Slice(result.Records, func(i, j int) bool {
		a, b := result.Records[i], result.Records[j]
		if a.Timestamp != b.Timestamp {
			return a.Timestamp > b.Timestamp
		}
		return a.ID < b.ID
	})
	if err := result.Validate(q); err != nil {
		return Snapshot{}, err
	}
	return result, nil
}
func normalize(member Member, feed Feed, q Query) (Record, error) {
	var raw map[string]json.RawMessage
	if json.Unmarshal([]byte(member.Value), &raw) != nil || raw == nil {
		return Record{}, ErrMalformed
	}
	hash := sha256.Sum256([]byte(feed.Key + "\x00" + strconv.FormatFloat(member.Score, 'g', -1, 64) + "\x00" + member.Value))
	row := Record{ID: hex.EncodeToString(hash[:]), Timestamp: member.Score, Outcome: feed.Outcome, Device: canonicalMAC(text(raw["mac"], 128)), Protocol: text(raw["pr"], 32), Direction: text(raw["fd"], 32), Count: number(raw["ct"], true), Duration: number(raw["du"], false)}
	sh, dh := ip(raw["sh"]), ip(raw["dh"])
	if feed.Outcome == "observed" {
		if sh == "" || dh == "" {
			return row, ErrMalformed
		}
		sourceLocal := text(raw["lh"], 128) == text(raw["sh"], 128)
		row.DeviceIP, row.Peer = dh, sh
		row.Upload, row.Download = number(raw["rb"], true), number(raw["ob"], true)
		row.DevicePort, row.PeerPort = port(raw["dp"]), firstPort(raw["sp"])
		if sourceLocal {
			row.DeviceIP, row.Peer = sh, dh
			row.Upload, row.Download = row.Download, row.Upload
			row.DevicePort, row.PeerPort = row.PeerPort, row.DevicePort
		}
		row.Rule = ruleID(raw["apid"])
	} else {
		kind := text(raw["type"], 16)
		if kind != "ip" && kind != "dns" && kind != "ntp" {
			return row, ErrMalformed
		}
		row.DeviceIP, row.Peer = sh, dh
		row.DevicePort, row.PeerPort = firstPort(raw["sp"]), port(raw["dp"])
		if kind != "dns" && row.Direction == "out" {
			row.DeviceIP, row.Peer = dh, sh
			row.DevicePort, row.PeerPort = row.PeerPort, row.DevicePort
		}
		if row.DeviceIP == "" {
			return row, ErrMalformed
		}
		if kind == "dns" {
			row.PeerName = text(raw["dn"], 253)
			value := float64(53)
			row.PeerPort = &value
		} else if kind == "ntp" {
			value := float64(123)
			row.PeerPort = &value
		}
		row.Rule = ruleID(raw["pid"])
		row.Reason = text(raw["reason"], 128)
	}
	if q.Scope == "local" {
		row.PeerDevice = canonicalMAC(text(raw["dmac"], 128))
	}
	return row, nil
}
func finite(n float64) bool { return !math.IsNaN(n) && !math.IsInf(n, 0) }
func text(raw json.RawMessage, max int) string {
	var s string
	if json.Unmarshal(raw, &s) != nil || len(s) > max || !utf8.ValidString(s) || strings.IndexFunc(s, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
		return ""
	}
	return s
}
func canonicalMAC(value string) string {
	if len(value) != 17 {
		return ""
	}
	mac, err := net.ParseMAC(value)
	if err != nil || len(mac) != 6 {
		return ""
	}
	return strings.ToUpper(mac.String())
}
func ip(raw json.RawMessage) string {
	value := text(raw, 128)
	parsed := net.ParseIP(value)
	if parsed == nil {
		return ""
	}
	return parsed.String()
}
func number(raw json.RawMessage, integer bool) *float64 {
	var value json.Number
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &value) != nil {
		return nil
	}
	n, err := value.Float64()
	if err != nil || !finite(n) || n < 0 || n > MaxSafeNumber || integer && n != math.Trunc(n) {
		return nil
	}
	return &n
}
func port(raw json.RawMessage) *float64 {
	n := number(raw, true)
	if n == nil {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			if parsed, e := strconv.ParseFloat(s, 64); e == nil && finite(parsed) && parsed == math.Trunc(parsed) {
				n = &parsed
			}
		}
	}
	if n == nil || *n < 0 || *n > 65535 {
		return nil
	}
	return n
}
func firstPort(raw json.RawMessage) *float64 {
	var values []json.RawMessage
	if json.Unmarshal(raw, &values) != nil || len(values) == 0 {
		return nil
	}
	return port(values[0])
}
func ruleID(raw json.RawMessage) string {
	value := text(raw, 20)
	if value == "" {
		var number json.Number
		if json.Unmarshal(raw, &number) == nil {
			value = number.String()
		}
	}
	if len(value) == 0 || len(value) > 20 {
		return ""
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return value
}

// Validate checks an untrusted transport reply before any server cache admits it.
func (s Snapshot) Validate(q Query) error {
	if s.Query != q || s.CapturedAt <= 0 || s.Coverage != "retained-global-feeds" || len(s.Records) > MaxRecords || s.RawCount < len(s.Records) || s.RawCount > MaxRecords || len(s.Feeds) != len(Feeds(q)) || q.Device == "" && s.RawCount != len(s.Records) {
		return ErrMalformed
	}
	rawCount := int64(0)
	feeds := Feeds(q)
	for i, feed := range s.Feeds {
		if feed.Outcome != feeds[i].Outcome || feed.WindowCount < 0 || feed.WindowCount > MaxRecords || feed.Retained < feed.WindowCount || feed.Retained <= 0 || feed.Retained > MaxSafeNumber {
			return ErrMalformed
		}
		rawCount += feed.WindowCount
		if feed.Oldest == nil || !finite(*feed.Oldest) || *feed.Oldest <= 0 {
			return ErrMalformed
		}
	}
	if rawCount != int64(s.RawCount) {
		return ErrMalformed
	}
	seen := map[string]bool{}
	checkText := func(value string, max int) bool {
		return len(value) <= max && utf8.ValidString(value) && strings.IndexFunc(value, func(r rune) bool { return r < 32 || r == 127 }) < 0
	}
	checkNumber := func(n *float64, integer bool, max float64) bool {
		return n == nil || finite(*n) && *n >= 0 && *n <= max && (!integer || *n == math.Trunc(*n))
	}
	for i, row := range s.Records {
		if len(row.ID) != 64 || row.ID != strings.ToLower(row.ID) || seen[row.ID] || !finite(row.Timestamp) || row.Timestamp < float64(q.Begin)/1000 || row.Timestamp > float64(q.End)/1000 {
			return ErrMalformed
		}
		if _, err := hex.DecodeString(row.ID); err != nil {
			return ErrMalformed
		}
		seen[row.ID] = true
		if row.Outcome != "observed" && row.Outcome != "blocked" || q.Outcome != "all" && row.Outcome != q.Outcome || q.Device != "" && row.Device != q.Device {
			return ErrMalformed
		}
		if row.Device != "" && canonicalMAC(row.Device) != row.Device || row.PeerDevice != "" && canonicalMAC(row.PeerDevice) != row.PeerDevice || q.Scope != "local" && row.PeerDevice != "" {
			return ErrMalformed
		}
		for _, value := range []string{row.DeviceIP, row.Peer} {
			if value != "" {
				parsed := net.ParseIP(value)
				if parsed == nil || parsed.String() != value {
					return ErrMalformed
				}
			}
		}
		if !checkText(row.PeerName, 253) || !checkText(row.Protocol, 32) || !checkText(row.Direction, 32) || !checkText(row.Reason, 128) {
			return ErrMalformed
		}
		if row.Rule != "" {
			encoded, _ := json.Marshal(row.Rule)
			if ruleID(encoded) != row.Rule {
				return ErrMalformed
			}
		}
		if !checkNumber(row.Upload, true, MaxSafeNumber) || !checkNumber(row.Download, true, MaxSafeNumber) || !checkNumber(row.Count, true, MaxSafeNumber) || !checkNumber(row.Duration, false, MaxSafeNumber) || !checkNumber(row.DevicePort, true, 65535) || !checkNumber(row.PeerPort, true, 65535) {
			return ErrMalformed
		}
		if i > 0 {
			prior := s.Records[i-1]
			if prior.Timestamp < row.Timestamp || prior.Timestamp == row.Timestamp && prior.ID >= row.ID {
				return ErrMalformed
			}
		}
	}
	return nil
}
func ErrorCode(err error) string {
	switch {
	case errors.Is(err, ErrInvalid):
		return "invalid"
	case errors.Is(err, ErrLimit):
		return "limit"
	case errors.Is(err, ErrUnavailable):
		return "unavailable"
	default:
		return "incomplete"
	}
}

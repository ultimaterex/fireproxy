// Package eventread freezes complete bounded observations of retained router
// event members. It does not reconstruct expired, deduplicated or failed writes.
package eventread

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fireproxy/pkg/sourceidentity"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const MaxRecords = 10000
const MaxBytes = 8 * 1024 * 1024
const MaxMemberBytes = 64 * 1024

// Leave room for the typed websocket envelope inside the shared 16 MiB read limit.
const MaxTransportBytes = 16*1024*1024 - 4096
const MaxWindowMS = int64(31 * 24 * time.Hour / time.Millisecond)
const maxSafe = 9007199254740991

var ErrInvalid = errors.New("invalid retained event query")
var ErrUnavailable = errors.New("retained event source unavailable")
var ErrLimit = errors.New("retained event snapshot limit exceeded; select a smaller window")
var ErrMalformed = errors.New("retained event members could not be captured completely")

type Query struct {
	Source string `json:"source"`
	Scope  string `json:"scope"`
	Begin  int64  `json:"begin,omitempty"`
	End    int64  `json:"end,omitempty"`
}

func (q Query) Normalize(now time.Time) (Query, error) {
	if q.Source != "system" && q.Source != "activity" {
		return q, ErrInvalid
	}
	switch q.Scope {
	case "retained":
		if q.Begin != 0 || q.End != 0 {
			return q, ErrInvalid
		}
	case "window":
		if q.Begin <= 0 || q.End <= q.Begin || q.End-q.Begin > MaxWindowMS || q.End > now.Add(time.Minute).UnixMilli() {
			return q, ErrInvalid
		}
	default:
		return q, ErrInvalid
	}
	return q, nil
}
func (q Query) Key() string {
	if q.Source == "system" {
		return "event:log"
	}
	if q.Source == "activity" {
		return "action:history"
	}
	return ""
}
func (q Query) ScoreBounds() (string, string) {
	if q.Scope == "retained" {
		return "-inf", "+inf"
	}
	if q.Source == "system" {
		return strconv.FormatInt(q.Begin, 10), strconv.FormatInt(q.End, 10)
	}
	return strconv.FormatFloat(float64(q.Begin)/1000, 'f', 3, 64), strconv.FormatFloat(float64(q.End)/1000, 'f', 3, 64)
}
func (q Query) Seconds(score float64) float64 {
	if q.Source == "system" {
		return score / 1000
	}
	return score
}

type Member struct {
	Value string
	Score float64
}
type RawFeed struct {
	SourceIdentity *sourceidentity.Raw
	Key            string
	Exists         bool
	Retained       int64
	WindowCount    int64
	Oldest         *float64
	Newest         *float64
	Rows           []Member
}

// AtomicReader captures all metadata and members in one atomic read. It must not
// continue pagination against live source offsets or swallow Redis failures.
type AtomicReader interface {
	Read(context.Context, Query) (RawFeed, error)
}

type Record struct {
	ID string `json:"id"`
	// Timestamp is the sorted-set score normalized to Unix seconds. The member's
	// reported time is separate because source APIs permit an existing ts field.
	Timestamp         float64  `json:"timestamp"`
	ReportedTimestamp *float64 `json:"reported_timestamp,omitempty"`
	Category          string   `json:"category"`
	Kind              string   `json:"kind"`
	Target            string   `json:"target,omitempty"`
	Actor             string   `json:"actor,omitempty"`
	Value             *float64 `json:"value,omitempty"`
	Previous          *float64 `json:"previous,omitempty"`
	Success           *bool    `json:"success,omitempty"`
}
type Snapshot struct {
	SourceIdentity *sourceidentity.Snapshot `json:"source_identity,omitempty"`
	Query          Query                    `json:"query"`
	CapturedAt     int64                    `json:"captured_at"`
	Coverage       string                   `json:"coverage"`
	RetainedCount  int64                    `json:"retained_count"`
	WindowCount    int64                    `json:"window_count"`
	Oldest         float64                  `json:"oldest"`
	Newest         float64                  `json:"newest"`
	RawCount       int                      `json:"raw_count"`
	ExcludedHidden int                      `json:"excluded_hidden"`
	Records        []Record                 `json:"records"`
}

func Capture(ctx context.Context, reader AtomicReader, q Query, now time.Time) (Snapshot, error) {
	q, err := q.Normalize(now)
	if err != nil {
		return Snapshot{}, err
	}
	if reader == nil {
		return Snapshot{}, ErrUnavailable
	}
	raw, err := reader.Read(ctx, q)
	if err != nil {
		return Snapshot{}, err
	}
	if raw.Key != q.Key() || !raw.Exists {
		return Snapshot{}, ErrUnavailable
	}
	if raw.Retained <= 0 || raw.WindowCount < 0 || raw.WindowCount > raw.Retained || raw.Oldest == nil || raw.Newest == nil || !stamp(q.Seconds(*raw.Oldest)) || !stamp(q.Seconds(*raw.Newest)) || *raw.Oldest > *raw.Newest {
		return Snapshot{}, ErrMalformed
	}
	if raw.WindowCount > MaxRecords {
		return Snapshot{}, ErrLimit
	}
	if int64(len(raw.Rows)) != raw.WindowCount || (q.Scope == "retained" && raw.WindowCount != raw.Retained) {
		return Snapshot{}, ErrMalformed
	}
	out := Snapshot{Query: q, CapturedAt: now.UnixMilli(), Coverage: "retained-members", RetainedCount: raw.Retained, WindowCount: raw.WindowCount, Oldest: q.Seconds(*raw.Oldest), Newest: q.Seconds(*raw.Newest), RawCount: len(raw.Rows), Records: []Record{}}
	if raw.SourceIdentity != nil {
		identity, err := sourceidentity.Normalize(*raw.SourceIdentity, now)
		if err != nil {
			return Snapshot{}, ErrMalformed
		}
		out.SourceIdentity = &identity
	}
	bytes := 0
	seen := map[string]bool{}
	for _, member := range raw.Rows {
		if !utf8.ValidString(member.Value) {
			return Snapshot{}, ErrMalformed
		}
		bytes += len(member.Value)
		if len(member.Value) > MaxMemberBytes || bytes > MaxBytes {
			return Snapshot{}, ErrLimit
		}
		ts := q.Seconds(member.Score)
		if !stamp(ts) || ts < out.Oldest || ts > out.Newest || (q.Scope == "window" && (ts < float64(q.Begin)/1000 || ts > float64(q.End)/1000)) {
			return Snapshot{}, ErrMalformed
		}
		sum := sha256.Sum256([]byte(q.Source + ":" + member.Value))
		id := hex.EncodeToString(sum[:])
		if seen[id] {
			return Snapshot{}, ErrMalformed
		}
		seen[id] = true
		record, hidden, err := normalize(member, q, id)
		if err != nil {
			return Snapshot{}, err
		}
		if hidden {
			out.ExcludedHidden++
			continue
		}
		out.Records = append(out.Records, record)
	}
	sort.Slice(out.Records, func(i, j int) bool {
		a, b := out.Records[i], out.Records[j]
		if a.Timestamp == b.Timestamp {
			return a.ID < b.ID
		}
		return a.Timestamp > b.Timestamp
	})
	if err := out.Validate(q); err != nil {
		return Snapshot{}, err
	}
	return out, nil
}
func object(raw json.RawMessage) map[string]json.RawMessage {
	var out map[string]json.RawMessage
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}
func text(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return clean(value)
}
func clean(value string) string {
	if !utf8.ValidString(value) {
		return ""
	}
	out := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(value))
	runes := []rune(out)
	if len(runes) > 256 {
		return string(runes[:256])
	}
	return out
}
func number(raw json.RawMessage) *float64 {
	var value float64
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &value) != nil || !finite(value) || math.Abs(value) > maxSafe {
		return nil
	}
	return &value
}
func truthy(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return false
	}
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case float64:
		return v != 0
	case string:
		return v != ""
	default:
		return true
	}
}
func normalize(member Member, q Query, id string) (Record, bool, error) {
	root := object(json.RawMessage(member.Value))
	if root == nil {
		return Record{}, false, ErrMalformed
	}
	out := Record{ID: id, Timestamp: q.Seconds(member.Score), Category: "unknown", Kind: "unknown"}
	if reported := number(root["ts"]); reported != nil {
		normalized := q.Seconds(*reported)
		if !stamp(normalized) {
			return Record{}, false, ErrMalformed
		}
		out.ReportedTimestamp = &normalized
	}
	if q.Source == "system" {
		category := text(root["event_type"])
		if category != "" {
			out.Category = category
		}
		switch category {
		case "state":
			out.Kind = text(root["state_type"])
			out.Target = text(root["state_key"])
			out.Value = number(root["state_value"])
			out.Previous = number(root["prev_state_value"])
		case "action":
			out.Kind = text(root["action_type"])
			out.Value = number(root["action_value"])
		default:
			out.Kind = category
		}
	} else {
		action := object(root["action"])
		appInfo := object(root["appInfo"])
		operator := object(appInfo["operator"])
		var operatorID string
		_ = json.Unmarshal(operator["id"], &operatorID)
		if truthy(action["autoTriggered"]) || operatorID == "bg_job" {
			return Record{}, true, nil
		}
		out.Category = text(root["mtype"])
		out.Kind = text(action["item"])
		out.Target = text(root["target"])
		out.Actor = text(appInfo["deviceName"])
		if string(root["success"]) == "true" || string(root["success"]) == "false" {
			var success bool
			_ = json.Unmarshal(root["success"], &success)
			out.Success = &success
		}
	}
	if out.Category == "" {
		out.Category = "unknown"
	}
	if out.Kind == "" {
		out.Kind = "unknown"
	}
	return out, false, nil
}
func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }
func stamp(value float64) bool  { return finite(value) && value > 0 && value < 253402300800 }
func validText(value string) bool {
	return utf8.ValidString(value) && len([]rune(value)) <= 256 && clean(value) == value
}
func (s Snapshot) Validate(q Query) error {
	if s.SourceIdentity != nil && (s.SourceIdentity.Validate() != nil || s.SourceIdentity.CapturedAt != s.CapturedAt) {
		return ErrMalformed
	}
	normalized, err := q.Normalize(time.UnixMilli(s.CapturedAt))
	if err != nil || normalized != q || s.Query != q || s.CapturedAt <= 0 || s.Coverage != "retained-members" || s.RetainedCount <= 0 || s.WindowCount < 0 || s.WindowCount > s.RetainedCount || s.WindowCount > MaxRecords || s.RawCount != int(s.WindowCount) || s.ExcludedHidden < 0 || len(s.Records)+s.ExcludedHidden != s.RawCount || s.Records == nil || !stamp(s.Oldest) || !stamp(s.Newest) || s.Oldest > s.Newest {
		return ErrMalformed
	}
	if q.Scope == "retained" && s.RetainedCount != s.WindowCount {
		return ErrMalformed
	}
	if q.Source == "system" && s.ExcludedHidden != 0 {
		return ErrMalformed
	}
	seen := map[string]bool{}
	for i, row := range s.Records {
		decoded, e := hex.DecodeString(row.ID)
		if e != nil || len(decoded) != 32 || strings.ToLower(row.ID) != row.ID || seen[row.ID] || !stamp(row.Timestamp) || row.Timestamp < s.Oldest || row.Timestamp > s.Newest || row.Kind == "" || row.Category == "" || !validText(row.Kind) || !validText(row.Category) || !validText(row.Target) || !validText(row.Actor) {
			return ErrMalformed
		}
		seen[row.ID] = true
		if row.ReportedTimestamp != nil && !stamp(*row.ReportedTimestamp) {
			return ErrMalformed
		}
		for _, value := range []*float64{row.Value, row.Previous} {
			if value != nil && (!finite(*value) || math.Abs(*value) > maxSafe) {
				return ErrMalformed
			}
		}
		if q.Source == "system" && (row.Actor != "" || row.Success != nil) {
			return ErrMalformed
		}
		if q.Source == "activity" && (row.Value != nil || row.Previous != nil) {
			return ErrMalformed
		}
		if q.Scope == "window" && (row.Timestamp < float64(q.Begin)/1000 || row.Timestamp > float64(q.End)/1000) {
			return ErrMalformed
		}
		if i > 0 {
			previous := s.Records[i-1]
			if previous.Timestamp < row.Timestamp || (previous.Timestamp == row.Timestamp && previous.ID >= row.ID) {
				return ErrMalformed
			}
		}
	}
	raw, err := json.Marshal(s)
	if err != nil || len(raw) > MaxTransportBytes {
		return ErrLimit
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

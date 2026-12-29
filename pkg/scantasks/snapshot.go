// Package scantasks describes atomically observed persisted scan metadata.
// It never establishes scanner process liveness, request ownership or complete
// historical retention, and never exports finding values or raw task identities.
package scantasks

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fireproxy/pkg/sourceidentity"
	"io"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxTasks          = 2048
	MaxSourceBytes    = 2 * 1024 * 1024
	MaxTransportBytes = 2 * 1024 * 1024
	Source            = "agent_redis_stored_tasks"
	Coverage          = "all_stored_task_metadata"
)

var (
	ErrUnavailable = errors.New("stored scan metadata unavailable")
	ErrMalformed   = errors.New("stored scan metadata malformed")
)

type Raw struct {
	SourceIdentity       *sourceidentity.Raw
	Exists               bool
	TasksPresent         bool
	SourceBytes          int64
	TasksJSON            string
	Overflow             bool
	StatusPresent        bool
	Status               string
	StatusOmitted        bool
	LastCompletedPresent bool
	LastCompletedText    string
	LastCompletedOmitted bool
}

// AtomicReader reads only the fixed stored tasks and status keys, once, without
// invoking the upstream getter that can mutate running status on missing data.
type AtomicReader interface {
	Read(context.Context) (Raw, error)
}
type Task struct {
	ID           string   `json:"id"`
	Scope        string   `json:"scope"`
	Device       string   `json:"device,omitempty"`
	State        string   `json:"state"`
	Started      float64  `json:"started"`
	Ended        *float64 `json:"ended,omitempty"`
	PendingHosts *int     `json:"pending_hosts,omitempty"`
	ResultRows   *int     `json:"result_rows,omitempty"`
}
type Snapshot struct {
	SourceIdentity  *sourceidentity.Snapshot `json:"source_identity,omitempty"`
	Source          string                   `json:"source"`
	Coverage        string                   `json:"coverage"`
	CapturedAt      int64                    `json:"captured_at"`
	Exists          bool                     `json:"exists"`
	TasksPresent    bool                     `json:"tasks_present"`
	SourceBytes     int64                    `json:"source_bytes"`
	Overflow        bool                     `json:"overflow"`
	TaskRows        *int                     `json:"task_rows,omitempty"`
	Tasks           []Task                   `json:"tasks"`
	InvalidTasks    int                      `json:"invalid_tasks"`
	Omitted         int                      `json:"omitted"`
	TasksComplete   bool                     `json:"tasks_complete"`
	StatusPresent   bool                     `json:"status_present"`
	Status          string                   `json:"status,omitempty"`
	LastCompleted   *float64                 `json:"last_completed,omitempty"`
	InvalidMetadata int                      `json:"invalid_metadata"`
}

func Capture(ctx context.Context, reader AtomicReader, now time.Time) (Snapshot, error) {
	if reader == nil || ctx.Err() != nil {
		return Snapshot{}, ErrUnavailable
	}
	raw, err := reader.Read(ctx)
	if err != nil {
		if errors.Is(err, ErrMalformed) {
			return Snapshot{}, ErrMalformed
		}
		return Snapshot{}, ErrUnavailable
	}
	if ctx.Err() != nil {
		return Snapshot{}, ErrUnavailable
	}
	return Normalize(raw, now)
}
func Normalize(raw Raw, now time.Time) (Snapshot, error) {
	out := Snapshot{Source: Source, Coverage: Coverage, CapturedAt: now.UnixMilli(), Exists: raw.Exists, TasksPresent: raw.TasksPresent, SourceBytes: raw.SourceBytes, Overflow: raw.Overflow, Tasks: []Task{}, StatusPresent: raw.StatusPresent}
	if raw.SourceIdentity != nil {
		identity, err := sourceidentity.Normalize(*raw.SourceIdentity, now)
		if err != nil {
			return Snapshot{}, ErrMalformed
		}
		out.SourceIdentity = &identity
	}
	if raw.SourceBytes < 0 || raw.SourceBytes > 9007199254740991 || !utf8.ValidString(raw.TasksJSON) || !raw.Exists && (raw.TasksPresent || raw.LastCompletedPresent) || !raw.TasksPresent && (raw.SourceBytes != 0 || raw.TasksJSON != "" || raw.Overflow) {
		return Snapshot{}, ErrMalformed
	}
	if raw.StatusPresent {
		if !raw.StatusOmitted && (raw.Status == "scanning" || raw.Status == "complete") {
			out.Status = raw.Status
		} else {
			out.InvalidMetadata++
		}
	}
	if raw.LastCompletedPresent {
		if !raw.LastCompletedOmitted {
			if n, err := strconv.ParseInt(raw.LastCompletedText, 10, 64); err == nil && strconv.FormatInt(n, 10) == raw.LastCompletedText && validTime(float64(n)) {
				value := float64(n)
				out.LastCompleted = &value
			} else {
				out.InvalidMetadata++
			}
		} else {
			out.InvalidMetadata++
		}
	}
	if raw.Overflow {
		if !raw.TasksPresent || raw.SourceBytes <= MaxSourceBytes || raw.TasksJSON != "" {
			return Snapshot{}, ErrMalformed
		}
		return out, out.Validate()
	}
	if raw.SourceBytes > MaxSourceBytes || int64(len(raw.TasksJSON)) != raw.SourceBytes {
		return Snapshot{}, ErrMalformed
	}
	if !raw.TasksPresent {
		return out, out.Validate()
	}
	decoder := json.NewDecoder(strings.NewReader(raw.TasksJSON))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return Snapshot{}, ErrMalformed
	}
	count := 0
	seen := map[string]bool{}
	for decoder.More() {
		keyToken, err := decoder.Token()
		key, ok := keyToken.(string)
		if err != nil || !ok || key == "" || seen[key] {
			return Snapshot{}, ErrMalformed
		}
		seen[key] = true
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return Snapshot{}, ErrMalformed
		}
		count++
		if count > MaxTasks {
			out.Omitted++
			continue
		}
		task, ok := normalizeTask(key, value)
		if !ok {
			out.InvalidTasks++
			out.Omitted++
			continue
		}
		out.Tasks = append(out.Tasks, task)
	}
	if token, err = decoder.Token(); err != nil || token != json.Delim('}') {
		return Snapshot{}, ErrMalformed
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return Snapshot{}, ErrMalformed
	}
	out.TaskRows = &count
	out.TasksComplete = out.Omitted == 0
	sort.Slice(out.Tasks, func(i, j int) bool {
		if out.Tasks[i].Started != out.Tasks[j].Started {
			return out.Tasks[i].Started > out.Tasks[j].Started
		}
		return out.Tasks[i].ID < out.Tasks[j].ID
	})
	return out, out.Validate()
}
func normalizeTask(key string, raw json.RawMessage) (Task, bool) {
	fields, fieldsOK := strictObject(raw)
	if !fieldsOK {
		return Task{}, false
	}
	var state string
	var started float64
	if json.Unmarshal(fields["state"], &state) != nil || !validState(state) || json.Unmarshal(fields["ts"], &started) != nil || !validTime(started) {
		return Task{}, false
	}
	out := Task{State: state, Started: started, Scope: "unknown"}
	if value, ok := fields["ets"]; ok {
		var ended float64
		if json.Unmarshal(value, &ended) != nil || !validTime(ended) || ended < started {
			return Task{}, false
		}
		out.Ended = &ended
	}
	if value, ok := fields["pendingHosts"]; ok {
		pending, valid := strictObject(value)
		if !valid {
			return Task{}, false
		}
		n := len(pending)
		out.PendingHosts = &n
	}
	if value, ok := fields["results"]; ok {
		var results []json.RawMessage
		if json.Unmarshal(value, &results) != nil || results == nil {
			return Task{}, false
		}
		n := len(results)
		out.ResultRows = &n
	}
	if device := canonicalMAC(key); device != "" {
		out.Scope = "device"
		out.Device = device
	} else if key == "0.0.0.0" {
		out.Scope = "system"
	} else if strings.HasPrefix(key, "cron_") {
		out.Scope = "scheduled"
	} else if strings.HasPrefix(key, "intf:") {
		out.Scope = "network"
	} else if strings.HasPrefix(key, "tag:") {
		out.Scope = "tag"
	}
	identity, _ := json.Marshal([]any{key, started})
	sum := sha256.Sum256(identity)
	out.ID = hex.EncodeToString(sum[:])
	return out, true
}
func canonicalMAC(value string) string {
	mac, err := net.ParseMAC(value)
	if err != nil || len(mac) != 6 {
		return ""
	}
	return strings.ToUpper(mac.String())
}
func validTime(n float64) bool {
	return n > 0 && n < 253402300800 && !math.IsNaN(n) && !math.IsInf(n, 0)
}
func validState(state string) bool {
	return state == "queued" || state == "scanning" || state == "complete" || state == "stopped"
}
func (s Snapshot) Validate() error {
	if s.SourceIdentity != nil && (s.SourceIdentity.Validate() != nil || s.SourceIdentity.CapturedAt != s.CapturedAt) {
		return ErrMalformed
	}
	if s.Source != Source || s.Coverage != Coverage || s.CapturedAt <= 0 || s.CapturedAt >= 253402300800000 || s.SourceBytes < 0 || s.SourceBytes > 9007199254740991 || s.Tasks == nil || len(s.Tasks) > MaxTasks || s.InvalidTasks < 0 || s.Omitted < s.InvalidTasks || s.InvalidMetadata < 0 || s.InvalidMetadata > 2 || !s.Exists && (s.TasksPresent || s.LastCompleted != nil) {
		return ErrMalformed
	}
	if !s.StatusPresent && s.Status != "" || s.Status != "" && s.Status != "complete" && s.Status != "scanning" || s.LastCompleted != nil && !validTime(*s.LastCompleted) {
		return ErrMalformed
	}
	if !s.TasksPresent {
		if s.TaskRows != nil || len(s.Tasks) != 0 || s.TasksComplete || s.Overflow || s.SourceBytes != 0 || s.Omitted != 0 || s.InvalidTasks != 0 {
			return ErrMalformed
		}
	} else if s.Overflow {
		if s.SourceBytes <= MaxSourceBytes || s.TaskRows != nil || len(s.Tasks) != 0 || s.TasksComplete || s.Omitted != 0 || s.InvalidTasks != 0 {
			return ErrMalformed
		}
	} else if s.SourceBytes < 2 || s.SourceBytes > MaxSourceBytes || s.TaskRows == nil || *s.TaskRows < 0 || *s.TaskRows != len(s.Tasks)+s.Omitted || s.TasksComplete != (s.Omitted == 0) {
		return ErrMalformed
	}
	seen := map[string]bool{}
	for _, task := range s.Tasks {
		id, err := hex.DecodeString(task.ID)
		if err != nil || len(id) != 32 || task.ID != strings.ToLower(task.ID) || seen[task.ID] || !validState(task.State) || !validTime(task.Started) || task.Ended != nil && (!validTime(*task.Ended) || *task.Ended < task.Started) || task.PendingHosts != nil && *task.PendingHosts < 0 || task.ResultRows != nil && *task.ResultRows < 0 {
			return ErrMalformed
		}
		seen[task.ID] = true
		switch task.Scope {
		case "device":
			if task.Device == "" || canonicalMAC(task.Device) != task.Device {
				return ErrMalformed
			}
		case "system", "scheduled", "network", "tag", "unknown":
			if task.Device != "" {
				return ErrMalformed
			}
		default:
			return ErrMalformed
		}
	}
	return nil
}
func ErrorCode(err error) string {
	if errors.Is(err, ErrMalformed) {
		return "malformed"
	}
	return "unavailable"
}

func strictObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, false
	}
	out := map[string]json.RawMessage{}
	for decoder.More() {
		keyToken, err := decoder.Token()
		key, ok := keyToken.(string)
		if err != nil || !ok {
			return nil, false
		}
		if _, exists := out[key]; exists {
			return nil, false
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return nil, false
		}
		out[key] = value
	}
	if token, err = decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, false
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil, false
	}
	return out, true
}

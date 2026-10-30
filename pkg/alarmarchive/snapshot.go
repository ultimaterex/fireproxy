// Package alarmarchive models a bounded observation of current archive-set
// membership and router-provided scores. It does not represent complete alarm
// history, review outcomes, or a correlated archive operation.
package alarmarchive

import (
	"context"
	"errors"
	"fireproxy/pkg/sourceidentity"
	"math"
	"strconv"
	"time"
)

const (
	MaxRecords = 2000
	Source     = "agent_redis_alarm_archive"
	Coverage   = "retained_archive_membership"
)

var (
	ErrUnavailable = errors.New("archive membership unavailable")
	ErrMalformed   = errors.New("archive membership malformed")
)

type RawRecord struct {
	ID    string
	Score float64
}

type Raw struct {
	SourceIdentity *sourceidentity.Raw
	Exists         bool
	Count          int64
	Overflow       bool
	Records        []RawRecord
}

type AtomicReader interface {
	Read(context.Context) (Raw, error)
}

type Record struct {
	ID    int64   `json:"id"`
	Score float64 `json:"archive_score"`
}

type Snapshot struct {
	SourceIdentity *sourceidentity.Snapshot `json:"source_identity,omitempty"`
	Source         string                   `json:"source"`
	Coverage       string                   `json:"coverage"`
	CapturedAt     int64                    `json:"captured_at"`
	Exists         bool                     `json:"exists"`
	Count          int64                    `json:"count"`
	Overflow       bool                     `json:"overflow"`
	Records        []Record                 `json:"records"`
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
	out := Snapshot{Source: Source, Coverage: Coverage, CapturedAt: now.UnixMilli(), Exists: raw.Exists, Count: raw.Count, Overflow: raw.Overflow, Records: []Record{}}
	if raw.SourceIdentity != nil {
		identity, err := sourceidentity.Normalize(*raw.SourceIdentity, now)
		if err != nil {
			return Snapshot{}, ErrMalformed
		}
		out.SourceIdentity = &identity
	}
	if raw.Count < 0 || raw.Count > 9007199254740991 || !raw.Exists && raw.Count != 0 || raw.Overflow != (raw.Count > MaxRecords) || raw.Overflow && len(raw.Records) != 0 || !raw.Overflow && int64(len(raw.Records)) != raw.Count {
		return Snapshot{}, ErrMalformed
	}
	for _, item := range raw.Records {
		id, err := strconv.ParseInt(item.ID, 10, 64)
		if err != nil || id <= 0 || id > 9007199254740991 || strconv.FormatInt(id, 10) != item.ID {
			return Snapshot{}, ErrMalformed
		}
		out.Records = append(out.Records, Record{ID: id, Score: item.Score})
	}
	if err := out.Validate(); err != nil {
		return Snapshot{}, err
	}
	return out, nil
}

func (s Snapshot) Validate() error {
	if s.SourceIdentity != nil && (s.SourceIdentity.Validate() != nil || s.SourceIdentity.CapturedAt != s.CapturedAt) {
		return ErrMalformed
	}
	if s.Source != Source || s.Coverage != Coverage || s.CapturedAt <= 0 || s.CapturedAt >= 253402300800000 || s.Count < 0 || s.Count > 9007199254740991 || !s.Exists && s.Count != 0 || s.Records == nil || s.Overflow != (s.Count > MaxRecords) || s.Overflow && len(s.Records) != 0 || !s.Overflow && int64(len(s.Records)) != s.Count {
		return ErrMalformed
	}
	seen := make(map[int64]bool, len(s.Records))
	for _, row := range s.Records {
		if row.ID <= 0 || row.ID > 9007199254740991 || seen[row.ID] || math.IsNaN(row.Score) || math.IsInf(row.Score, 0) || row.Score <= 0 || row.Score >= 253402300800 {
			return ErrMalformed
		}
		seen[row.ID] = true
	}
	return nil
}

func ErrorCode(err error) string {
	if errors.Is(err, ErrUnavailable) {
		return "unavailable"
	}
	return "malformed"
}

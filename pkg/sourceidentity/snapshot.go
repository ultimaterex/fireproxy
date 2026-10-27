// Package sourceidentity models a reported router-group identity observation.
// It is not physical attestation or operation correlation.
package sourceidentity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

const MaxSourceBytes = 256
const MaxTransportBytes = 4096
const Source = "agent_redis_gid"

var ErrUnavailable = errors.New("reported agent source identity unavailable")
var ErrMalformed = errors.New("reported agent source identity malformed")
var ErrInvalidIdentity = errors.New("opaque group identity unavailable or outside supported bounds")

type Raw struct {
	Present bool
	Size    int64
	Value   string
}
type AtomicReader interface {
	Read(context.Context) (Raw, error)
}
type Snapshot struct {
	Source      string `json:"source"`
	CapturedAt  int64  `json:"captured_at"`
	State       string `json:"state"`
	SourceBytes int64  `json:"source_bytes"`
	Digest      string `json:"digest,omitempty"`
}

// Digest hashes exact opaque identifier bytes. It deliberately does not trim,
// case-fold, interpret UUIDs or read any adjacent credential fields.
func Digest(value string) (string, error) {
	if value == "" || len(value) > MaxSourceBytes || !utf8.ValidString(value) {
		return "", ErrInvalidIdentity
	}
	sum := sha256.Sum256(append([]byte("fireproxy.source.gid.v1\x00"), []byte(value)...))
	return hex.EncodeToString(sum[:]), nil
}
func Capture(ctx context.Context, reader AtomicReader, now time.Time) (Snapshot, error) {
	if reader == nil {
		return Snapshot{}, ErrUnavailable
	}
	raw, err := reader.Read(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	return Normalize(raw, now)
}

// Normalize validates metadata read atomically alongside another dataset.
func Normalize(raw Raw, now time.Time) (Snapshot, error) {
	if raw.Size < 0 || raw.Size > 9007199254740991 || (!raw.Present && (raw.Size != 0 || raw.Value != "")) {
		return Snapshot{}, ErrMalformed
	}
	out := Snapshot{Source: Source, CapturedAt: now.UnixMilli(), SourceBytes: raw.Size, State: "missing"}
	if raw.Present {
		if raw.Size > MaxSourceBytes {
			if raw.Value != "" {
				return Snapshot{}, ErrMalformed
			}
			out.State = "overflow"
		} else {
			if int64(len(raw.Value)) != raw.Size {
				return Snapshot{}, ErrMalformed
			}
			digest, err := Digest(raw.Value)
			if err != nil {
				out.State = "invalid"
			} else {
				out.State = "reported"
				out.Digest = digest
			}
		}
	}
	if out.Validate() != nil {
		return Snapshot{}, ErrMalformed
	}
	return out, nil
}
func (s Snapshot) Validate() error {
	if s.Source != Source || s.CapturedAt <= 0 || s.CapturedAt >= 253402300800000 || s.SourceBytes < 0 || s.SourceBytes > 9007199254740991 {
		return ErrMalformed
	}
	switch s.State {
	case "reported":
		decoded, err := hex.DecodeString(s.Digest)
		if err != nil || len(decoded) != 32 || s.Digest != strings.ToLower(s.Digest) || s.SourceBytes < 1 || s.SourceBytes > MaxSourceBytes {
			return ErrMalformed
		}
	case "missing":
		if s.SourceBytes != 0 || s.Digest != "" {
			return ErrMalformed
		}
	case "invalid":
		if s.SourceBytes > MaxSourceBytes || s.Digest != "" {
			return ErrMalformed
		}
	case "overflow":
		if s.SourceBytes <= MaxSourceBytes || s.Digest != "" {
			return ErrMalformed
		}
	default:
		return ErrMalformed
	}
	return nil
}
func ErrorCode(err error) string {
	if errors.Is(err, ErrUnavailable) {
		return "unavailable"
	}
	return "malformed"
}

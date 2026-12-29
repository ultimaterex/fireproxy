package scantasks

import (
	"encoding/json"
	"fireproxy/pkg/sourceidentity"
	"strings"
	"testing"
	"time"
)

func TestAtomicIdentityCapturedAndValidated(t *testing.T) {
	now := time.Unix(1700000006, 0)
	raw := scanRaw("{}")
	capture := func() (Snapshot, error) { return Normalize(raw, now) }
	s, err := capture()
	if err != nil || s.SourceIdentity != nil {
		t.Fatal("legacy capture changed")
	}
	raw.SourceIdentity = &sourceidentity.Raw{Present: true, Size: 4, Value: " Gid"}
	s, err = capture()
	if err != nil || s.SourceIdentity == nil || s.SourceIdentity.CapturedAt != s.CapturedAt || s.SourceIdentity.State != "reported" {
		t.Fatalf("missing atomic identity %v %+v", err, s)
	}
	b, _ := json.Marshal(s)
	if strings.Contains(string(b), " Gid") {
		t.Fatal("raw identity leaked")
	}
	s.SourceIdentity.CapturedAt++
	if s.Validate() == nil {
		t.Fatal("independent observation timestamp accepted as atomic")
	}
	raw.SourceIdentity = &sourceidentity.Raw{Present: false, Size: 4, Value: " Gid"}
	if _, err = capture(); err != ErrMalformed {
		t.Fatal("malformed atomic identity accepted")
	}
	for _, id := range []sourceidentity.Raw{{}, {Present: true}, {Present: true, Size: 257}} {
		raw.SourceIdentity = &id
		s, err = capture()
		if err != nil || s.SourceIdentity == nil || s.SourceIdentity.Digest != "" {
			t.Fatal("unknown identity blocked valid data or produced digest")
		}
	}
}

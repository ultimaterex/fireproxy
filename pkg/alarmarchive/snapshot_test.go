package alarmarchive

import (
	"context"
	"errors"
	"fireproxy/pkg/sourceidentity"
	"math"
	"testing"
	"time"
)

type fakeReader struct {
	raw Raw
	err error
}

func (r fakeReader) Read(context.Context) (Raw, error) { return r.raw, r.err }

func TestCaptureRetainedScoresDoNotCompareHostClocks(t *testing.T) {
	identity := &sourceidentity.Raw{Present: true, Size: 3, Value: "gid"}
	raw := Raw{Exists: true, Count: 2, SourceIdentity: identity, Records: []RawRecord{{ID: "42", Score: 1700000200.25}, {ID: "43", Score: 1700000200.25}}}
	snapshot, err := Capture(context.Background(), fakeReader{raw: raw}, time.Unix(1700000000, 0))
	if err != nil || snapshot.Validate() != nil || snapshot.SourceIdentity == nil || snapshot.SourceIdentity.State != "reported" || len(snapshot.Records) != 2 || snapshot.Records[0].Score != 1700000200.25 {
		t.Fatalf("capture: %+v, %v", snapshot, err)
	}
}

func TestCaptureMissingAndOverflowRemainExplicit(t *testing.T) {
	for _, raw := range []Raw{{Records: nil}, {Exists: true, Count: MaxRecords + 1, Overflow: true}} {
		snapshot, err := Normalize(raw, time.Unix(1700000000, 0))
		if err != nil || snapshot.Validate() != nil || len(snapshot.Records) != 0 || snapshot.Exists != raw.Exists || snapshot.Overflow != raw.Overflow {
			t.Fatalf("capture: %+v, %v", snapshot, err)
		}
	}
}

func TestMalformedScoresAndInconsistentBoundsFailClosed(t *testing.T) {
	for _, raw := range []Raw{
		{Count: 1, Records: []RawRecord{{ID: "1", Score: 1}}},
		{Exists: true, Count: 1, Records: []RawRecord{{ID: "01", Score: 1}}},
		{Exists: true, Count: 1, Records: []RawRecord{{ID: "1", Score: math.NaN()}}},
		{Exists: true, Count: 2, Records: []RawRecord{{ID: "1", Score: 1}, {ID: "1", Score: 2}}},
		{Exists: true, Count: MaxRecords + 1, Records: []RawRecord{{ID: "1", Score: 1}}},
		{Exists: true, Count: 1, Overflow: true},
	} {
		if _, err := Normalize(raw, time.Unix(1700000000, 0)); !errors.Is(err, ErrMalformed) {
			t.Fatalf("accepted malformed capture: %+v, %v", raw, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Capture(ctx, fakeReader{}, time.Now()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("canceled capture: %v", err)
	}
}

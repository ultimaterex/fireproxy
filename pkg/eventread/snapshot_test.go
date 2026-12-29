package eventread

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

type fakeReader struct {
	raw   RawFeed
	err   error
	calls int
}

func (r *fakeReader) Read(context.Context, Query) (RawFeed, error) { r.calls++; return r.raw, r.err }
func rawEvents(source string, count int) RawFeed {
	score := 1500.0
	if source == "system" {
		score *= 1000
	}
	rows := []Member{}
	for i := 0; i < count; i++ {
		value := fmt.Sprintf(`{"ts":%g,"event_type":"state","state_type":"wan_conn","state_key":"synthetic-wan","state_value":0,"prev_state_value":1,"secret":"SECRET-%d"}`, score, i)
		if source == "activity" {
			value = fmt.Sprintf(`{"ts":1500,"target":"synthetic-object","mtype":"set","success":false,"action":{"item":"policy","value":{"password":"SECRET-%d"}},"appInfo":{"deviceName":"Synthetic operator","token":"SECRET"}}`, i)
		}
		rows = append(rows, Member{Value: value, Score: score})
	}
	return RawFeed{Key: (Query{Source: source}).Key(), Exists: true, Retained: int64(count), WindowCount: int64(count), Oldest: &score, Newest: &score, Rows: rows}
}
func retainedQuery(source string) Query { return Query{Source: source, Scope: "retained"} }

func TestCaptureAllRetainedTimestampTiesPreservesIdentityAndSanitizes(t *testing.T) {
	for _, source := range []string{"system", "activity"} {
		t.Run(source, func(t *testing.T) {
			reader := &fakeReader{raw: rawEvents(source, 650)}
			snapshot, err := Capture(context.Background(), reader, retainedQuery(source), time.Unix(2001, 0))
			if err != nil || snapshot.Validate(snapshot.Query) != nil || snapshot.RawCount != 650 || len(snapshot.Records) != 650 || snapshot.RetainedCount != 650 || snapshot.WindowCount != 650 || snapshot.Coverage != "retained-members" || reader.calls != 1 {
				t.Fatalf("snapshot rows%d raw%d %v", len(snapshot.Records), snapshot.RawCount, err)
			}
			if snapshot.Oldest != 1500 || snapshot.Newest != 1500 || snapshot.Records[0].Timestamp != 1500 {
				t.Fatal("source score units not normalized")
			}
			seen := map[string]bool{}
			for _, row := range snapshot.Records {
				if seen[row.ID] {
					t.Fatal("equal timestamps collapsed distinct source members")
				}
				seen[row.ID] = true
			}
			raw, _ := json.Marshal(snapshot)
			if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "password") || strings.Contains(string(raw), `"appInfo"`) {
				t.Fatal("raw source context leaked")
			}
			if source == "activity" && (snapshot.Records[0].Success == nil || *snapshot.Records[0].Success) {
				t.Fatal("failed action was lost")
			}
		})
	}
}

func TestCaptureActivityAppliesSourceHiddenRuleAfterFullAcquisition(t *testing.T) {
	rows := []Member{}
	for i, auto := range []string{`true`, `"yes"`, `1`, `[]`, `{}`, `false`, `0`, `""`, `null`} {
		rows = append(rows, Member{Score: 1500, Value: fmt.Sprintf(`{"ts":1500,"mtype":"cmd","action":{"item":"policy","autoTriggered":%s},"private":%d}`, auto, i)})
	}
	rows = append(rows, Member{Score: 1500, Value: `{"ts":1500,"action":{"item":"policy"},"appInfo":{"operator":{"id":"bg_job"}}}`}, Member{Score: 1500, Value: `{"ts":1500,"action":{"item":"policy"},"appInfo":{"operator":{"id":" bg_job "}}}`})
	raw := rawEvents("activity", 1)
	raw.Rows = rows
	raw.Retained = int64(len(rows))
	raw.WindowCount = raw.Retained
	snapshot, err := Capture(context.Background(), &fakeReader{raw: raw}, retainedQuery("activity"), time.Unix(2001, 0))
	if err != nil || snapshot.RawCount != 11 || snapshot.ExcludedHidden != 6 || len(snapshot.Records) != 5 {
		t.Fatalf("source visibility rule snapshot %+v err%v", snapshot, err)
	}
}

func TestScanActionEventsRemainBoundedAndDoNotExposeTaskLabels(t *testing.T) {
	raw := rawEvents("system", 2)
	raw.Rows = []Member{
		{Score: 1500000, Value: `{"ts":1500000,"event_type":"action","action_type":"weak_password_scan_start","action_value":1,"labels":{"key":"PRIVATE-TARGET","trigger":"manual","numOfHosts":1}}`},
		{Score: 1500000, Value: `{"ts":1500000,"event_type":"action","action_type":"weak_password_scan_complete","action_value":1,"labels":{"key":"PRIVATE-TARGET","numOfWeakPasswords":3,"duration":10}}`},
	}
	snapshot, err := Capture(context.Background(), &fakeReader{raw: raw}, retainedQuery("system"), time.Unix(2001, 0))
	if err != nil || len(snapshot.Records) != 2 || snapshot.Coverage != "retained-members" {
		t.Fatalf("capture failed: %+v, %v", snapshot, err)
	}
	kinds := map[string]bool{}
	for _, row := range snapshot.Records {
		if row.Category != "action" || row.Value == nil || *row.Value != 1 {
			t.Fatalf("unexpected action: %+v", row)
		}
		kinds[row.Kind] = true
	}
	if !kinds["weak_password_scan_start"] || !kinds["weak_password_scan_complete"] {
		t.Fatalf("scan actions not preserved: %v", kinds)
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil || strings.Contains(string(encoded), "PRIVATE-TARGET") || strings.Contains(string(encoded), "numOfWeakPasswords") || strings.Contains(string(encoded), "labels") {
		t.Fatalf("raw scan labels exposed: %s, %v", encoded, err)
	}
}

func TestCaptureWindowCompletenessDoesNotInferHistoricalCoverage(t *testing.T) {
	for _, source := range []string{"system", "activity"} {
		raw := rawEvents(source, 1)
		raw.Rows = []Member{}
		raw.WindowCount = 0
		query := Query{Source: source, Scope: "window", Begin: 1600000, End: 1700000}
		snapshot, err := Capture(context.Background(), &fakeReader{raw: raw}, query, time.Unix(2001, 0))
		if err != nil || snapshot.RawCount != 0 || len(snapshot.Records) != 0 || snapshot.RetainedCount != 1 || snapshot.Oldest != 1500 {
			t.Fatalf("zero-window vs retained missing source %+v %v", snapshot, err)
		}
		missing := raw
		missing.Exists = false
		if _, err := Capture(context.Background(), &fakeReader{raw: missing}, query, time.Unix(2001, 0)); !errors.Is(err, ErrUnavailable) {
			t.Fatal("absent source became complete empty history")
		}
	}
}

func TestCaptureLimitsMalformedAndReadErrorsFailExplicitly(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*RawFeed)
		want error
	}{
		{"overflow", func(r *RawFeed) { r.Retained = MaxRecords + 1; r.WindowCount = MaxRecords + 1 }, ErrLimit},
		{"missing member", func(r *RawFeed) { r.Rows = nil }, ErrMalformed},
		{"bad JSON", func(r *RawFeed) { r.Rows[0].Value = `{` }, ErrMalformed},
		{"null member", func(r *RawFeed) { r.Rows[0].Value = `null` }, ErrMalformed},
		{"wrong feed", func(r *RawFeed) { r.Key = "arbitrary:key" }, ErrUnavailable},
		{"bad score", func(r *RawFeed) { r.Rows[0].Score = math.NaN() }, ErrMalformed},
		{"missing retention metadata", func(r *RawFeed) { r.Oldest = nil }, ErrMalformed},
		{"wrong count", func(r *RawFeed) { r.WindowCount = 0 }, ErrMalformed},
		{"invalid UTF8", func(r *RawFeed) { r.Rows[0].Value = string([]byte{0xff}) }, ErrMalformed},
		{"oversized member", func(r *RawFeed) { r.Rows[0].Value = strings.Repeat("x", MaxMemberBytes+1) }, ErrLimit},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw := rawEvents("system", 1)
			test.edit(&raw)
			snapshot, err := Capture(context.Background(), &fakeReader{raw: raw}, retainedQuery("system"), time.Unix(2001, 0))
			if !errors.Is(err, test.want) || snapshot.Records != nil {
				t.Fatalf("error became partial success %+v %v", snapshot, err)
			}
		})
	}
	if _, err := Capture(context.Background(), &fakeReader{err: ErrUnavailable}, retainedQuery("system"), time.Unix(2001, 0)); !errors.Is(err, ErrUnavailable) {
		t.Fatal("read error swallowed")
	}
	raw := rawEvents("system", 2)
	raw.Rows[1] = raw.Rows[0]
	if _, err := Capture(context.Background(), &fakeReader{raw: raw}, retainedQuery("system"), time.Unix(2001, 0)); !errors.Is(err, ErrMalformed) {
		t.Fatal("duplicate source identity silently removed")
	}
}

func TestQueryNormalizationAndFixedScoreUnits(t *testing.T) {
	now := time.Unix(2001, 0)
	for _, query := range []Query{{Source: "redis:key", Scope: "retained"}, {Source: "system", Scope: "retained", Begin: 1}, {Source: "system", Scope: "window", Begin: 1, End: 1}, {Source: "system", Scope: "window", Begin: 1, End: MaxWindowMS + 2}, {Source: "system", Scope: "window", Begin: 1, End: now.Add(2 * time.Minute).UnixMilli()}, {Source: "system", Scope: "other"}} {
		reader := &fakeReader{}
		if _, err := Capture(context.Background(), reader, query, now); !errors.Is(err, ErrInvalid) || reader.calls != 0 {
			t.Fatalf("invalid query reached reader %+v %v", query, err)
		}
	}
	q := Query{Source: "system", Scope: "window", Begin: 1000123, End: 2000456}
	min, max := q.ScoreBounds()
	if min != "1000123" || max != "2000456" {
		t.Fatalf("system score bounds %s %s", min, max)
	}
	q.Source = "activity"
	min, max = q.ScoreBounds()
	if min != "1000.123" || max != "2000.456" {
		t.Fatalf("activity score bounds %s %s", min, max)
	}
	q.Scope = "retained"
	q.Begin = 0
	q.End = 0
	min, max = q.ScoreBounds()
	if min != "-inf" || max != "+inf" {
		t.Fatal("full retained capture has hidden window")
	}
}

func TestScoreTimeAndReportedTimeRemainDistinct(t *testing.T) {
	raw := rawEvents("system", 1)
	raw.Rows[0].Value = `{"ts":1499000,"event_type":"state","state_type":"wan_conn","state_value":1}`
	snapshot, err := Capture(context.Background(), &fakeReader{raw: raw}, retainedQuery("system"), time.Unix(2001, 0))
	if err != nil || snapshot.Records[0].Timestamp != 1500 || snapshot.Records[0].ReportedTimestamp == nil || *snapshot.Records[0].ReportedTimestamp != 1499 {
		t.Fatalf("different source times collapsed %+v %v", snapshot, err)
	}
}

func TestSnapshotRejectsForgedCoverageAndMutation(t *testing.T) {
	base, err := Capture(context.Background(), &fakeReader{raw: rawEvents("system", 2)}, retainedQuery("system"), time.Unix(2001, 0))
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(*Snapshot){func(s *Snapshot) { s.WindowCount++ }, func(s *Snapshot) { s.ExcludedHidden = 1 }, func(s *Snapshot) { s.RetainedCount++ }, func(s *Snapshot) { s.Coverage = "complete-history" }, func(s *Snapshot) { s.Query.Source = "activity" }, func(s *Snapshot) { s.Records[0].ID = "wrong" }, func(s *Snapshot) { s.Records[1].ID = s.Records[0].ID }, func(s *Snapshot) { s.Records[0].Actor = "not-system-data" }, func(s *Snapshot) { s.Records[0].Timestamp = 0 }, func(s *Snapshot) { s.Records[0], s.Records[1] = s.Records[1], s.Records[0] }} {
		data, _ := json.Marshal(base)
		var changed Snapshot
		_ = json.Unmarshal(data, &changed)
		edit(&changed)
		if changed.Validate(base.Query) == nil {
			t.Fatalf("forged snapshot accepted %+v", changed)
		}
	}
}

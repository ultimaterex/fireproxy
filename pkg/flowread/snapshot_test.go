package flowread

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

type fakeReader struct {
	calls int
	data  []RawFeed
	feeds []Feed
}

func (r *fakeReader) Read(_ context.Context, feeds []Feed, _ Query) ([]RawFeed, error) {
	r.calls++
	r.feeds = feeds
	return r.data, nil
}
func testQuery() Query {
	return Query{Scope: "network", Outcome: "observed", Begin: 1000000, End: 2000000}
}
func member(extra string) Member {
	return Member{Score: 1500, Value: `{"mac":"02:00:00:00:00:01","sh":"192.0.2.1","dh":"203.0.113.2","lh":"192.0.2.1","sp":[1234],"dp":443,"ob":10,"rb":20,"pr":"tcp","fd":"in"` + extra + `}`}
}
func feed(q Query, rows []Member) RawFeed {
	oldest := float64(1500)
	for _, row := range rows {
		if row.Score < oldest {
			oldest = row.Score
		}
	}
	return RawFeed{Key: Feeds(q)[0].Key, Exists: true, Retained: int64(len(rows)), WindowCount: int64(len(rows)), Oldest: &oldest, Rows: rows}
}
func TestCapturePreservesLargeTimestampTiesAndPrivateRowIdentity(t *testing.T) {
	q := testQuery()
	rows := make([]Member, 6001)
	for i := range rows {
		rows[i] = member(fmt.Sprintf(`,"privateIntel":{"private":"SECRET-%d"}`, i))
	}
	reader := &fakeReader{data: []RawFeed{feed(q, rows)}}
	snapshot, err := Capture(context.Background(), reader, q, time.Unix(2001, 0))
	if err != nil || len(snapshot.Records) != 6001 || reader.calls != 1 || snapshot.RawCount != 6001 {
		t.Fatalf("tie capture %d %v", len(snapshot.Records), err)
	}
	seen := map[string]bool{}
	last := ""
	for _, row := range snapshot.Records {
		if seen[row.ID] || row.ID <= last {
			t.Fatal("ties lost or unstable order")
		}
		seen[row.ID] = true
		last = row.ID
		if row.Upload == nil || *row.Upload != 10 || row.Download == nil || *row.Download != 20 {
			t.Fatal("byte direction")
		}
	}
	encoded, _ := json.Marshal(snapshot)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "privateIntel") {
		t.Fatal("unknown payload exposed")
	}
	// Reversing the transport order cannot change the frozen total ordering.
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}
	again, _ := Capture(context.Background(), reader, q, time.Unix(2001, 0))
	for i := range again.Records {
		if again.Records[i].ID != snapshot.Records[i].ID {
			t.Fatal("input order affected tie ordering")
		}
	}
}
func TestCaptureLocalPeerOrientationAndUnknownBlockedBytes(t *testing.T) {
	q := testQuery()
	q.Scope = "local"
	q.Device = "02:00:00:00:00:02"
	raw := member(`,"dmac":"02:00:00:00:00:02"`)
	r := &fakeReader{data: []RawFeed{feed(q, []Member{raw})}}
	result, err := Capture(context.Background(), r, q, time.Unix(2001, 0))
	if err != nil || len(result.Records) != 1 {
		t.Fatal(err)
	}
	row := result.Records[0]
	if row.Device != q.Device || row.DeviceIP != "203.0.113.2" || row.Peer != "192.0.2.1" || row.Upload == nil || *row.Upload != 20 || row.Download == nil || *row.Download != 10 || row.DevicePort == nil || *row.DevicePort != 443 || row.Direction != "out" {
		t.Fatalf("local reverse %+v", row)
	}
	q.Outcome = "blocked"
	q.Device = ""
	raw.Value = `{"mac":"02:00:00:00:00:01","type":"dns","sh":"192.0.2.1","dn":"synthetic.invalid","pid":"42","reason":"rule"}`
	r.data = []RawFeed{feed(q, []Member{raw})}
	result, err = Capture(context.Background(), r, q, time.Unix(2001, 0))
	if err != nil {
		t.Fatal(err)
	}
	row = result.Records[0]
	if row.Upload != nil || row.Download != nil || row.Count != nil || row.PeerName != "synthetic.invalid" || row.PeerPort == nil || *row.PeerPort != 53 || row.Rule != "42" {
		t.Fatalf("audit semantics %+v", row)
	}
}
func TestCaptureRejectsMissingTruncatedOversizedAndMalformedFeeds(t *testing.T) {
	q := testQuery()
	valid := feed(q, []Member{member("")})
	cases := []struct {
		name string
		raw  RawFeed
		want error
	}{{"missing", RawFeed{Key: valid.Key}, ErrUnavailable}, {"count", RawFeed{Key: valid.Key, Exists: true, Retained: 2, WindowCount: 2, Rows: valid.Rows}, ErrMalformed}, {"limit", RawFeed{Key: valid.Key, Exists: true, Retained: MaxRecords + 1, WindowCount: MaxRecords + 1}, ErrLimit}, {"json", feed(q, []Member{{Value: "bad", Score: 1500}}), ErrMalformed}, {"size", feed(q, []Member{member(`,"large":"` + strings.Repeat("s", MaxMemberBytes) + `"`)}), ErrLimit}, {"duplicate", feed(q, []Member{member(""), member("")}), ErrMalformed}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snapshot, err := Capture(context.Background(), &fakeReader{data: []RawFeed{tc.raw}}, q, time.Unix(2001, 0))
			if !errors.Is(err, tc.want) || len(snapshot.Records) != 0 {
				t.Fatalf("partial snapshot accepted %v", err)
			}
		})
	}
	r := &fakeReader{}
	q.Device = "bad;redis-key"
	if _, err := Capture(context.Background(), r, q, time.Unix(2001, 0)); !errors.Is(err, ErrInvalid) || r.calls != 0 {
		t.Fatal("invalid query touched source")
	}
}
func TestCaptureInclusiveBoundariesAndMixedFeedRequirements(t *testing.T) {
	q := testQuery()
	q.Outcome = "all"
	first, last := member(`,"entry":1`), member(`,"entry":2`)
	first.Score = float64(q.Begin) / 1000
	last.Score = float64(q.End) / 1000
	oldest := float64(1000)
	observed := RawFeed{Oldest: &oldest, Key: Feeds(q)[0].Key, Exists: true, Retained: 2, WindowCount: 2, Rows: []Member{first, last}}
	blocked := RawFeed{Oldest: &oldest, Key: Feeds(q)[1].Key, Exists: true, Retained: 1, WindowCount: 0, Rows: []Member{}}
	r := &fakeReader{data: []RawFeed{observed, blocked}}
	snapshot, err := Capture(context.Background(), r, q, time.Unix(2001, 0))
	if err != nil || len(snapshot.Records) != 2 || snapshot.Records[0].Timestamp != 2000 || len(r.feeds) != 2 {
		t.Fatal("inclusive or mixed-feed snapshot", err)
	}
	blocked.Exists = false
	r.data[1] = blocked
	if _, err := Capture(context.Background(), r, q, time.Unix(2001, 0)); !errors.Is(err, ErrUnavailable) {
		t.Fatal("missing blocked feed became zero")
	}
}

func TestCaptureDoesNotSilentlyExcludeUnknownDeviceOwnership(t *testing.T) {
	q := testQuery()
	q.Device = "02:00:00:00:00:02"
	for _, scope := range []string{"network", "local"} {
		q.Scope = scope
		raw := member("")
		if scope == "network" {
			raw.Value = strings.Replace(raw.Value, `"mac":"02:00:00:00:00:01",`, "", 1)
		}
		snapshot, err := Capture(context.Background(), &fakeReader{data: []RawFeed{feed(q, []Member{raw})}}, q, time.Unix(2001, 0))
		if !errors.Is(err, ErrMalformed) || len(snapshot.Records) != 0 {
			t.Fatal("unknown owner became a false device zero")
		}
	}
}

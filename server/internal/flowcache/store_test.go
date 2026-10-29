package flowcache

import (
	"errors"
	"fireproxy/pkg/flowread"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func cacheFixture(n int) flowread.Snapshot {
	oldest := float64(1500)
	q := flowread.Query{Scope: "network", Outcome: "all", Begin: 1000000, End: 2000000}
	snapshot := flowread.Snapshot{Query: q, CapturedAt: 2001000, Coverage: "retained-global-feeds", RawCount: n, Records: []flowread.Record{}, Feeds: []flowread.FeedCoverage{{Outcome: "observed", Retained: int64(n), WindowCount: int64(n), Oldest: &oldest}, {Outcome: "blocked", Retained: 1, WindowCount: 0, Oldest: &oldest}}}
	for i := 0; i < n; i++ {
		upload, download := float64(i), float64(2*i)
		protocol := "tcp"
		if i%2 == 1 {
			protocol = "udp"
		}
		snapshot.Records = append(snapshot.Records, flowread.Record{ID: fmt.Sprintf("%064x", i+1), Timestamp: 1500, Outcome: "observed", Protocol: protocol, DeviceIP: "192.0.2.1", Peer: "203.0.113.1", Upload: &upload, Download: &download})
	}
	return snapshot
}
func cacheStore(t *testing.T) *Store {
	t.Helper()
	store, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return store
}
func TestFrozenSnapshotPagesRetainEveryTieAndSameFilterAggregate(t *testing.T) {
	store := cacheStore(t)
	snapshot := cacheFixture(6001)
	id, err := store.Put(snapshot, 1)
	if err != nil {
		t.Fatal(err)
	}
	cursor := ""
	seen := map[string]bool{}
	total := 0
	var expected Summary
	for {
		page, err := store.Page(id, 1, " TCP ", cursor, 100)
		if err != nil {
			t.Fatal(err)
		}
		if page.Filter != "tcp" || page.Summary.Rows != 3001 || page.Summary.Blocked != 0 {
			t.Fatal("filter aggregate does not cover whole snapshot")
		}
		if len(page.Summary.Histogram) != 1 || page.Summary.Histogram[0].Count != page.Summary.Rows || page.Summary.Histogram[0].Upload == nil || *page.Summary.Histogram[0].Upload != *page.Summary.Upload || page.Summary.Histogram[0].UploadRows != page.Summary.UploadRows {
			t.Fatal("hourly bytes/counts differ from the full filtered population")
		}
		if total == 0 {
			expected = page.Summary
		} else if page.Summary.Upload == nil || *page.Summary.Upload != *expected.Upload || page.Summary.Rows != expected.Rows {
			t.Fatal("aggregate changed with page")
		}
		for _, row := range page.Records {
			if seen[row.ID] || row.Protocol != "tcp" {
				t.Fatal("repeat or wrong filter")
			}
			seen[row.ID] = true
			total++
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if total != 3001 {
		t.Fatal("timestamp ties lost")
	}
	// Source mutation and caller mutations cannot alter the cached population.
	*snapshot.Records[0].Upload = 999999
	page, _ := store.Page(id, 1, "tcp", "", 25)
	first := *page.Records[0].Upload
	*page.Records[0].Upload = 999999
	*page.Snapshot.Feeds[0].Oldest = 999999
	again, _ := store.Page(id, 1, "tcp", "", 25)
	if *again.Records[0].Upload != first || *again.Snapshot.Feeds[0].Oldest != 1500 {
		t.Fatal("snapshot escaped mutable references")
	}
}
func TestSnapshotCursorBindsIdentityFilterAndLimit(t *testing.T) {
	store := cacheStore(t)
	id, _ := store.Put(cacheFixture(60), 1)
	page, _ := store.Page(id, 1, "", "", 25)
	other, _ := store.Put(cacheFixture(60), 1)
	for _, request := range []struct {
		id, filter, cursor string
		limit              int
	}{{id, "tcp", page.NextCursor, 25}, {id, "", page.NextCursor, 50}, {other, "", page.NextCursor, 25}, {id, "", page.NextCursor + "x", 25}, {id, "", strings.Repeat("z", 200), 25}} {
		if _, err := store.Page(request.id, 1, request.filter, request.cursor, request.limit); !errors.Is(err, ErrCursor) {
			t.Fatal("forged/stale cursor accepted")
		}
	}
}
func TestSnapshotExpirySourceChangeAndBoundedEviction(t *testing.T) {
	store := cacheStore(t)
	now := time.Unix(2000, 0)
	store.now = func() time.Time { return now }
	id, _ := store.Put(cacheFixture(1), 1)
	now = now.Add(IdleTTL - time.Second)
	if _, err := store.Page(id, 1, "", "", 25); err != nil {
		t.Fatal("active snapshot expired early")
	}
	now = now.Add(2 * time.Second)
	if _, err := store.Page(id, 1, "", "", 25); err != nil {
		t.Fatal("idle TTL did not extend")
	}
	now = now.Add(IdleTTL)
	if _, err := store.Page(id, 1, "", "", 25); !errors.Is(err, ErrExpired) {
		t.Fatal("expired snapshot silently refreshed")
	}
	id, _ = store.Put(cacheFixture(1), 1)
	if _, err := store.Page(id, 2, "", "", 25); !errors.Is(err, ErrSourceChanged) {
		t.Fatal("source ownership changed silently")
	}
	ids := []string{}
	for i := 0; i < MaxSessions+1; i++ {
		id, _ := store.Put(cacheFixture(1), 1)
		ids = append(ids, id)
	}
	if len(store.sessions) != MaxSessions {
		t.Fatal("unbounded snapshot count")
	}
	if _, err := store.Page(ids[0], 1, "", "", 25); !errors.Is(err, ErrExpired) {
		t.Fatal("oldest snapshot not evicted")
	}
	if _, err := store.Page(ids[len(ids)-1], 1, "", "", 25); err != nil {
		t.Fatal(err)
	}
}

func TestMetadataReportsRemainingServerLease(t *testing.T) {
	store := cacheStore(t)
	now := time.Unix(2000, 0)
	store.now = func() time.Time { return now }
	entry := &session{data: cacheFixture(1), expires: now.Add(1500 * time.Millisecond)}
	if got := store.metadata(entry).ExpiresInMS; got != 1500 {
		t.Fatalf("remaining lease = %d, want 1500 ms", got)
	}
	now = now.Add(2 * time.Second)
	if got := store.metadata(entry).ExpiresInMS; got != 0 {
		t.Fatalf("expired lease = %d, want zero", got)
	}
}
func TestSnapshotKnownZeroUnknownBytesAndOverflow(t *testing.T) {
	zero, max := float64(0), float64(flowread.MaxSafeNumber)
	rows := []flowread.Record{{Outcome: "blocked", Timestamp: 1500}, {Outcome: "observed", Timestamp: 1500, Upload: &zero}}
	summary := Summarize(rows, "all")
	if summary.Upload == nil || *summary.Upload != 0 || summary.UploadRows != 1 || summary.Download != nil || summary.BlockedPercent == nil || *summary.BlockedPercent != 50 {
		t.Fatal("unknown bytes/denominator fabricated")
	}
	one := float64(1)
	summary = Summarize([]flowread.Record{{Upload: &max}, {Upload: &one}}, "observed")
	if !summary.UploadOverflow || summary.Upload != nil || summary.BlockedPercent != nil {
		t.Fatal("unsafe aggregate precision")
	}
	empty := Summarize(nil, "all")
	if empty.BlockedPercent != nil || empty.Upload != nil {
		t.Fatal("empty population became byte/percentage zero")
	}
}
func TestSnapshotAllAndDetailsAreCopiesAndRespectIdentity(t *testing.T) {
	store := cacheStore(t)
	id, _ := store.Put(cacheFixture(3), 1)
	all, err := store.All(id, 1)
	if err != nil || len(all.Records) != 3 {
		t.Fatal(err)
	}
	detail, err := store.Detail(id, all.Records[0].ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	*detail.Record.Download = 999
	again, _ := store.Detail(id, all.Records[0].ID, 1)
	if *again.Record.Download == 999 {
		t.Fatal("detail changed cache")
	}
	if _, err := store.Detail(id, strings.Repeat("f", 64), 1); !errors.Is(err, ErrExpired) {
		t.Fatal("missing record became a phantom")
	}
}
func TestSnapshotConcurrentReadersAndCaptures(t *testing.T) {
	store := cacheStore(t)
	id, _ := store.Put(cacheFixture(100), 1)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 5; j++ {
				_, _ = store.Page(id, 1, "tcp", "", 25)
				_, _ = store.Put(cacheFixture(2), 1)
			}
		}()
	}
	wg.Wait()
	if len(store.sessions) > MaxSessions || store.bytes > MaxSerializedBytes {
		t.Fatal("cache bounds failed")
	}
}

func TestSnapshotHistogramByteCoverageAndPrecisionMatchFullPopulation(t *testing.T) {
	zero, one, max := float64(0), float64(1), float64(flowread.MaxSafeNumber)
	rows := []flowread.Record{
		{Timestamp: 3601, Outcome: "observed", Upload: &zero, Download: &one},
		{Timestamp: 3602, Outcome: "blocked"},
		{Timestamp: 7201, Outcome: "blocked"},
		{Timestamp: 10801, Outcome: "observed", Upload: &max},
		{Timestamp: 10802, Outcome: "observed", Upload: &one},
	}
	s := Summarize(rows, "all")
	if len(s.Histogram) != 3 {
		t.Fatal("fabricated empty buckets", s.Histogram)
	}
	first, unknown, overflow := s.Histogram[0], s.Histogram[1], s.Histogram[2]
	if first.Timestamp != 3600 || first.Count != 2 || first.Upload == nil || *first.Upload != 0 || first.UploadRows != 1 || first.Download == nil || *first.Download != 1 || first.DownloadRows != 1 {
		t.Fatal("known zero/partial counter coverage lost", first)
	}
	if unknown.Upload != nil || unknown.Download != nil || unknown.UploadRows != 0 || unknown.Count != 1 {
		t.Fatal("unknown became zero", unknown)
	}
	if overflow.Upload != nil || !overflow.UploadOverflow || overflow.UploadRows != 2 || s.Upload != nil || !s.UploadOverflow {
		t.Fatal("unsafe bucket or overall total exposed", overflow, s)
	}
	count := 0
	for _, bin := range s.Histogram {
		count += bin.Count
	}
	if count != s.Rows {
		t.Fatal("histogram denominator differs")
	}
}

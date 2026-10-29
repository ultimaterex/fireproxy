package eventcache

import (
	"context"
	"encoding/json"
	"errors"
	"fireproxy/pkg/eventread"
	"fmt"
	"strings"
	"testing"
	"time"
)

type fixtureReader struct{ count int }

func (r fixtureReader) Read(context.Context, eventread.Query) (eventread.RawFeed, error) {
	score := 1500000.0
	raw := eventread.RawFeed{Key: "event:log", Exists: true, Retained: int64(r.count), WindowCount: int64(r.count), Oldest: &score, Newest: &score, Rows: []eventread.Member{}}
	for i := 0; i < r.count; i++ {
		kind := "wan_conn"
		if i%2 == 0 {
			kind = "dns_state"
		}
		raw.Rows = append(raw.Rows, eventread.Member{Score: score, Value: fmt.Sprintf(`{"ts":1500000,"event_type":"state","state_type":%q,"state_key":"synthetic-wan","state_value":%d,"private":"SECRET-%d"}`, kind, i, i)})
	}
	return raw, nil
}
func fixtureSnapshot(t *testing.T, count int) eventread.Snapshot {
	t.Helper()
	snapshot, err := eventread.Capture(context.Background(), fixtureReader{count}, eventread.Query{Source: "system", Scope: "retained"}, time.Unix(2001, 0))
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}
func fixtureStore(t *testing.T) *Store {
	t.Helper()
	store, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return store
}
func TestFrozenPagesRetainAllTiesAndFilterConsistentSummary(t *testing.T) {
	store := fixtureStore(t)
	id, err := store.Put(fixtureSnapshot(t, 137), 1)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	cursor := ""
	total := 0
	for {
		page, err := store.Page(id, 1, "", cursor, 25)
		if err != nil {
			t.Fatal(err)
		}
		if page.Summary.Rows != 137 || page.Snapshot.RawCount != 137 || page.Snapshot.TotalRecords != 137 || len(page.Summary.Kinds) != 2 {
			t.Fatalf("page summary %+v", page)
		}
		for _, row := range page.Records {
			if seen[row.ID] {
				t.Fatal("equal-score row repeated between pages")
			}
			seen[row.ID] = true
			total++
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
	}
	if total != 137 {
		t.Fatalf("lost retained members %d", total)
	}
	page, err := store.Page(id, 1, " WAN_CONN ", "", 10)
	if err != nil || page.Filter != "wan_conn" || page.Summary.Rows != 68 || len(page.Summary.Kinds) != 1 || page.Summary.Kinds[0].Count != 68 {
		t.Fatalf("filter summary %+v %v", page, err)
	}
	if _, err := store.Page(id, 1, "dns_state", page.NextCursor, 10); !errors.Is(err, ErrCursor) {
		t.Fatal("cursor continued with another filter")
	}
	if _, err := store.Page(id, 1, "wan_conn", page.NextCursor, 25); !errors.Is(err, ErrCursor) {
		t.Fatal("cursor continued with another page size")
	}
	other, err := store.Put(fixtureSnapshot(t, 1), 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Page(other, 1, "wan_conn", page.NextCursor, 10); !errors.Is(err, ErrCursor) {
		t.Fatal("cursor used against another capture")
	}
}
func TestFrozenCaptureAndReturnedValuesCannotMutateStore(t *testing.T) {
	store := fixtureStore(t)
	original := fixtureSnapshot(t, 2)
	expected := original.Records[0]
	id, err := store.Put(original, 1)
	if err != nil {
		t.Fatal(err)
	}
	original.Records[0].Kind = "changed"
	*original.Records[0].Value = 999
	page, err := store.Page(id, 1, "", "", 25)
	if err != nil || page.Records[0].Kind != expected.Kind || *page.Records[0].Value == 999 {
		t.Fatal("input mutation altered frozen capture")
	}
	*page.Records[0].Value = 888
	page.Records[0].Target = "changed"
	detail, err := store.Detail(id, expected.ID, 1)
	if err != nil || *detail.Record.Value == 888 || detail.Record.Target == "changed" {
		t.Fatal("page mutation altered stored record")
	}
	*detail.Record.Value = 777
	all, err := store.All(id, 1)
	if err != nil || *all.Records[0].Value == 777 {
		t.Fatal("detail mutation altered capture")
	}
	encoded, _ := json.Marshal(all)
	if strings.Contains(string(encoded), "SECRET") {
		t.Fatal("raw member escaped cache")
	}
}
func TestGenerationExpiryEvictionAndForgedCursors(t *testing.T) {
	store := fixtureStore(t)
	now := time.Unix(2001, 0)
	store.now = func() time.Time { return now }
	id, _ := store.Put(fixtureSnapshot(t, 20), 1)
	page, _ := store.Page(id, 1, "", "", 10)
	if _, err := store.Page(id, 1, "", page.NextCursor+"x", 10); !errors.Is(err, ErrCursor) {
		t.Fatal("tampered cursor accepted")
	}
	if _, err := store.Page(id, 1, "line\nbreak", "", 10); !errors.Is(err, ErrCursor) {
		t.Fatal("control characters accepted")
	}
	if _, err := store.All(id, 2); !errors.Is(err, ErrSourceChanged) {
		t.Fatal("replacement source retained old snapshot")
	}
	if _, err := store.All(id, 1); !errors.Is(err, ErrExpired) {
		t.Fatal("source-changed capture restored by old generation")
	}
	id, _ = store.Put(fixtureSnapshot(t, 1), 1)
	now = now.Add(IdleTTL)
	if _, err := store.All(id, 1); !errors.Is(err, ErrExpired) {
		t.Fatal("expired capture returned")
	}
	first, _ := store.Put(fixtureSnapshot(t, 1), 1)
	for i := 0; i < MaxSessions; i++ {
		if _, err := store.Put(fixtureSnapshot(t, 1), 1); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.All(first, 1); !errors.Is(err, ErrExpired) {
		t.Fatal("session bound did not evict old capture")
	}
	bad := fixtureSnapshot(t, 1)
	bad.RawCount++
	if _, err := store.Put(bad, 1); !errors.Is(err, eventread.ErrMalformed) {
		t.Fatal("forged complete coverage stored")
	}
	if _, err := store.Put(fixtureSnapshot(t, 1), 0); !errors.Is(err, eventread.ErrMalformed) {
		t.Fatal("unknown generation stored")
	}
}

func TestMetadataReportsRemainingServerLease(t *testing.T) {
	store := fixtureStore(t)
	now := time.Unix(2001, 0)
	store.now = func() time.Time { return now }
	entry := &session{data: fixtureSnapshot(t, 1), expires: now.Add(1500 * time.Millisecond)}
	if got := store.metadata(entry).ExpiresInMS; got != 1500 {
		t.Fatalf("remaining lease = %d, want 1500 ms", got)
	}
	now = now.Add(2 * time.Second)
	if got := store.metadata(entry).ExpiresInMS; got != 0 {
		t.Fatalf("expired lease = %d, want zero", got)
	}
}

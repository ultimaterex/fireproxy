package svclogs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fireproxy/pkg/agentws"
)

func TestCollectSourceFailureIsNotEmptySuccess(t *testing.T) {
	store := &CursorStore{Journal: map[string]string{"a": "start"}}
	c := &Collector{Store: store, Units: map[string]string{"a": "unbound"}, Journal: &JournalReader{Units: map[string]string{"a": "unbound"}, Run: func(string, string, int, int) (string, string, error) { return "", "", errors.New("read failed") }}}
	batches, pending, err := c.Collect(1)
	if err == nil || batches != nil || pending != nil || store.Journal["a"] != "start" {
		t.Fatal("source failure became acknowledged empty read")
	}
}

func TestCollectFilteredFullJournalPageStillRequestsCatchup(t *testing.T) {
	store := &CursorStore{Journal: map[string]string{"a": "start"}}
	units := map[string]string{"a": "unbound"}
	c := &Collector{Store: store, Units: units, Journal: &JournalReader{Units: units, Limit: 1, Run: func(_ string, after string, _ int, _ int) (string, string, error) {
		if after == "start" {
			return `{"__CURSOR":"c1","MESSAGE":"ordinary","PRIORITY":"6"}` + "\n", "c1", nil
		}
		return `{"__CURSOR":"c2","MESSAGE":"error later","PRIORITY":"3"}` + "\n", "c2", nil
	}}}
	first, pending, err := c.Collect(1)
	if err != nil || len(first) != 1 || len(first[0].Lines) != 0 || !pending.More || pending.Journal["a"] != "c1" {
		t.Fatalf("filtered page falsely finished: %+v %+v %v", first, pending, err)
	}
	if err := c.ApplyCursors(pending); err != nil {
		t.Fatal(err)
	}
	next, _, err := c.Collect(1)
	if err != nil || len(next) != 1 || len(next[0].Lines) != 1 || next[0].Lines[0].Line != "error later" {
		t.Fatalf("later event unavailable: %+v %v", next, err)
	}
}

func TestCollectBatchLimitDefersSourceCursorsUntilTheirRecordsFit(t *testing.T) {
	store := &CursorStore{Journal: map[string]string{"a": "start", "b": "start"}}
	aclPath := filepath.Join(t.TempDir(), "acl.log")
	if err := os.WriteFile(aclPath, []byte("[ACL][Blocked] synthetic\n"), 0600); err != nil {
		t.Fatal(err)
	}
	units := map[string]string{"a": "unbound", "b": "firerouter"}
	runner := func(unit, after string, _ int, limit int) (string, string, error) {
		if after != "start" {
			return "", after, nil
		}
		var rows []string
		for i := 0; i < limit; i++ {
			rows = append(rows, fmt.Sprintf(`{"__CURSOR":"%s-%d","MESSAGE":"error %s %d","PRIORITY":"3"}`, unit, i, unit, i))
		}
		return strings.Join(rows, "\n") + "\n", fmt.Sprintf("%s-%d", unit, limit-1), nil
	}
	c := &Collector{Store: store, Units: units, Journal: &JournalReader{Units: units, Run: runner, Limit: 200}, ACL: &ACLFileReader{Path: aclPath}}
	batches, pending, err := c.Collect(1)
	if err != nil || len(batches) != 1 || len(batches[0].Lines) != 200 {
		t.Fatalf("first batch %d %v", len(batches), err)
	}
	if pending.Journal["a"] != "a-199" || pending.Journal["b"] != "start" || pending.ACLOffset != 0 || !pending.More {
		t.Fatalf("deferred sources advanced: %+v", pending)
	}
	if err := c.ApplyCursors(pending); err != nil {
		t.Fatal(err)
	}
	_, pending, err = c.Collect(1)
	if err != nil || pending.Journal["b"] != "b-199" || pending.ACLOffset != 0 || !pending.More {
		t.Fatalf("second source not delivered: %+v %v", pending, err)
	}
	if err := c.ApplyCursors(pending); err != nil {
		t.Fatal(err)
	}
	batches, pending, err = c.Collect(1)
	if err != nil || len(batches) != 1 || len(batches[0].Lines) != 1 || pending.ACLOffset == 0 {
		t.Fatalf("ACL not replayed: %+v %+v %v", batches, pending, err)
	}
}

func TestCollectShrinksByteLimitedJournalReadWithoutSkipping(t *testing.T) {
	store := &CursorStore{Journal: map[string]string{"a": "start"}}
	units := map[string]string{"a": "unbound"}
	runner := func(_ string, after string, _ int, limit int) (string, string, error) {
		start := 0
		if after != "start" {
			if _, err := fmt.Sscanf(after, "c%d", &start); err != nil {
				return "", after, err
			}
			start++
		}
		var rows []string
		for i := start; i < 4 && len(rows) < limit; i++ {
			rows = append(rows, fmt.Sprintf(`{"__CURSOR":"c%d","MESSAGE":"error %s %d","PRIORITY":"3"}`, i, strings.Repeat("x", 40000), i))
		}
		if len(rows) == 0 {
			return "", after, nil
		}
		return strings.Join(rows, "\n") + "\n", fmt.Sprintf("c%d", start+len(rows)-1), nil
	}
	c := &Collector{Store: store, Units: units, Journal: &JournalReader{Units: units, Run: runner, Limit: 4}}
	for _, want := range []string{"c1", "c3"} {
		batches, pending, err := c.Collect(2)
		if err != nil || len(batches) != 2 || pending.Journal["a"] != want || batches[1].Dropped != 0 {
			t.Fatalf("byte-limited capture %+v %+v %v", batches, pending, err)
		}
		if err := c.ApplyCursors(pending); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOneOversizedLogLineDoesNotWedgeSingleBatch(t *testing.T) {
	batches, dropped := splitBatches([]agentws.LogLine{{Line: strings.Repeat("x", MaxBytesPerBatch+1)}}, 1)
	if dropped != 0 || len(batches) != 1 || len(batches[0].Lines) != 1 {
		t.Fatal("single large row was dropped")
	}
}

func TestBusyJournalCannotStarveACLSource(t *testing.T) {
	store := &CursorStore{Journal: map[string]string{"a": "start"}}
	path := filepath.Join(t.TempDir(), "acl.log")
	if err := os.WriteFile(path, []byte("[ACL][Blocked] synthetic\n"), 0600); err != nil {
		t.Fatal(err)
	}
	units := map[string]string{"a": "unbound"}
	runner := func(_ string, after string, _ int, limit int) (string, string, error) {
		var rows []string
		for i := 0; i < limit; i++ {
			rows = append(rows, fmt.Sprintf(`{"__CURSOR":"%s-%d","MESSAGE":"error %d","PRIORITY":"3"}`, after, i, i))
		}
		return strings.Join(rows, "\n") + "\n", after + "-last", nil
	}
	c := &Collector{Store: store, Units: units, Journal: &JournalReader{Units: units, Run: runner, Limit: 200}, ACL: &ACLFileReader{Path: path}}
	_, first, err := c.Collect(1)
	if err != nil || first.ACLOffset != 0 {
		t.Fatalf("initial source order %+v %v", first, err)
	}
	if err := c.ApplyCursors(first); err != nil {
		t.Fatal(err)
	}
	_, second, err := c.Collect(1)
	if err != nil || second.ACLOffset == 0 {
		t.Fatalf("busy journal starved ACL %+v %v", second, err)
	}
}

func TestCollectCapsAndMultiBatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.json")
	st, err := LoadCursorStore(path)
	if err != nil {
		t.Fatal(err)
	}
	st.Journal["unbound.service"] = "c0"
	st.Journal["firerouter.service"] = "c0"
	st.Journal["firerouter_dns.service"] = "c0"
	st.inited = true
	_ = st.Save()

	var msgs []string
	for i := 0; i < 250; i++ {
		msgs = append(msgs, `{"__CURSOR":"cX","MESSAGE":"error line `+strings.Repeat("x", 20)+`","PRIORITY":"3"}`)
	}
	stdout := strings.Join(msgs, "\n") + "\n"

	c := &Collector{
		Store: st,
		Journal: &JournalReader{Run: func(unit, after string, sinceDays, limit int) (string, string, error) {
			if unit != "unbound.service" {
				return "", after, nil
			}
			return stdout, "cX", nil
		}},
	}
	batches, pending, err := c.Collect(2)
	if err != nil {
		t.Fatal(err)
	}
	if len(batches) != 2 {
		t.Fatalf("batches %d", len(batches))
	}
	if !batches[1].Done {
		t.Fatal("last should be Done")
	}
	if len(batches[0].Lines) != MaxLinesPerBatch {
		t.Fatalf("batch0 lines %d", len(batches[0].Lines))
	}
	if pending.Journal["unbound.service"] != "cX" {
		t.Fatalf("%+v", pending)
	}
	if st.Journal["unbound.service"] != "c0" {
		t.Fatal("store advanced early")
	}
	if err := c.ApplyCursors(pending); err != nil {
		t.Fatal(err)
	}
	if st.Journal["unbound.service"] != "cX" {
		t.Fatal("apply failed")
	}
}

func TestCollectFirstBootSeeds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.json")
	st, _ := LoadCursorStore(path)
	sawSince := false
	c := &Collector{
		Store:     st,
		SinceDays: 7,
		Journal: &JournalReader{Run: func(unit, after string, sinceDays, limit int) (string, string, error) {
			if after != "" && after != CursorNow {
				t.Fatalf("want seed after empty/now got %q", after)
			}
			if sinceDays != 7 {
				t.Fatalf("sinceDays %d", sinceDays)
			}
			sawSince = true
			return `{"__CURSOR":"seed1","MESSAGE":"error boom","PRIORITY":"3","__REALTIME_TIMESTAMP":"1000000"}` + "\n", "seed1", nil
		}},
	}
	batches, pending, err := c.Collect(5)
	if err != nil {
		t.Fatal(err)
	}
	if !sawSince {
		t.Fatal("expected seed read")
	}
	if len(batches) < 1 || len(batches[0].Lines) < 1 {
		t.Fatalf("%+v", batches)
	}
	if pending.Journal["unbound.service"] != "seed1" {
		t.Fatalf("%+v", pending.Journal)
	}
}

func TestCollectDropsObsoleteUnitKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.json")
	st, _ := LoadCursorStore(path)
	st.Journal["dnsmasq.service"] = "old"
	st.Journal["unbound.service"] = "c1"
	st.inited = true
	c := &Collector{
		Store: st,
		Journal: &JournalReader{Run: func(unit, after string, sinceDays, limit int) (string, string, error) {
			return "", after, nil
		}},
	}
	_, pending, err := c.Collect(1)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := pending.Journal["dnsmasq.service"]; ok {
		t.Fatal("obsolete key kept")
	}
}

func TestSplitBatchByteCap(t *testing.T) {
	big := agentws.LogLine{TS: 1, Source: "unbound", Severity: "err", Line: strings.Repeat("y", MaxBytesPerBatch/2)}
	lines := []agentws.LogLine{big, big, big}
	batches, dropped := splitBatches(lines, 5)
	if len(batches) < 2 {
		t.Fatalf("want multi batch got %d dropped=%d", len(batches), dropped)
	}
}

func TestParseFollowJSON(t *testing.T) {
	raw := `{"MESSAGE":"fatal fail","PRIORITY":"3","_SYSTEMD_UNIT":"unbound.service","__REALTIME_TIMESTAMP":"2000000"}`
	ln := parseFollowJSON(raw, DefaultUnits)
	if ln == nil || ln.Source != "unbound" {
		t.Fatalf("%+v", ln)
	}
	spam := `{"MESSAGE":"zero TTL record, return NULL","PRIORITY":"4","_SYSTEMD_UNIT":"firerouter_dns.service"}`
	if parseFollowJSON(spam, DefaultUnits) != nil {
		t.Fatal("expected denylist drop")
	}
}

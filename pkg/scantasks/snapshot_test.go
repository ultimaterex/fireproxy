package scantasks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func scanRaw(tasks string) Raw {
	return Raw{Exists: true, TasksPresent: true, SourceBytes: int64(len(tasks)), TasksJSON: tasks, StatusPresent: true, Status: "complete", LastCompletedPresent: true, LastCompletedText: "1700000005"}
}
func TestCompletePersistedInventoryExcludesCredentialsAndRawIdentities(t *testing.T) {
	raw := scanRaw(`{"02:00:00:00:00:01":{"state":"scanning","ts":1700000000.25,"pendingHosts":{"SECRET-GUID":1},"results":[{"password":"SECRET-PASSWORD","username":"SECRET-USER"}]},"cron_SECRET-TASK":{"state":"complete","ts":1699999999,"ets":1700000002,"pendingHosts":{},"results":[]},"intf:SECRET-INTERFACE":{"state":"queued","ts":1700000001,"pendingHosts":{},"results":[]},"tag:SECRET-TAG":{"state":"stopped","ts":1700000001,"ets":1700000002}}`)
	snapshot, err := Normalize(raw, time.Unix(1700000006, 0))
	if err != nil || !snapshot.TasksComplete || snapshot.TaskRows == nil || *snapshot.TaskRows != 4 || len(snapshot.Tasks) != 4 || snapshot.InvalidTasks != 0 {
		t.Fatalf("capture %v %+v", err, snapshot)
	}
	encoded, _ := json.Marshal(snapshot)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "password") || strings.Contains(string(encoded), "username") || strings.Contains(string(encoded), "pendingHosts") {
		t.Fatal("private source values crossed DTO boundary")
	}
	found := false
	for _, row := range snapshot.Tasks {
		if row.Device == "02:00:00:00:00:01" {
			found = true
			if row.Scope != "device" || row.PendingHosts == nil || *row.PendingHosts != 1 || row.ResultRows == nil || *row.ResultRows != 1 {
				t.Fatal("source-safe counters missing")
			}
		}
	}
	if !found || snapshot.Status != "complete" {
		t.Fatal("stored global status and task states must remain independent")
	}
}
func TestMissingEmptyMalformedAndOverflowAreNeverConflated(t *testing.T) {
	missing, err := Normalize(Raw{}, time.Now())
	if err != nil || missing.TasksComplete || missing.TasksPresent || missing.TaskRows != nil {
		t.Fatal("missing claimed empty")
	}
	empty, err := Normalize(scanRaw(`{}`), time.Now())
	if err != nil || !empty.TasksComplete || empty.TaskRows == nil || *empty.TaskRows != 0 {
		t.Fatal("explicit empty unavailable")
	}
	for _, payload := range []string{"", "null", "[]", string([]byte{123, 34, 255, 34, 58, 123, 125, 125}), `{"x":{}} {}`, `{"x":{},"x":{}}`} {
		if _, err := Normalize(scanRaw(payload), time.Now()); !errors.Is(err, ErrMalformed) {
			t.Fatalf("accepted malformed payload %q", payload)
		}
	}
	overflow, err := Normalize(Raw{Exists: true, TasksPresent: true, SourceBytes: MaxSourceBytes + 1, Overflow: true}, time.Now())
	if err != nil || !overflow.Overflow || overflow.TasksComplete || overflow.TaskRows != nil || len(overflow.Tasks) != 0 {
		t.Fatal("overflow claimed no tasks")
	}
	row := `{"state":"queued","ts":1700000000}`
	parts := []string{}
	for i := 0; i < MaxTasks+3; i++ {
		parts = append(parts, fmt.Sprintf(`"raw-%d":%s`, i, row))
	}
	bounded, err := Normalize(scanRaw("{"+strings.Join(parts, ",")+"}"), time.Now())
	if err != nil || bounded.TasksComplete || *bounded.TaskRows != MaxTasks+3 || bounded.Omitted != 3 || len(bounded.Tasks) != MaxTasks {
		t.Fatal("task limit not disclosed")
	}
}
func TestInvalidTaskRowsAndMetadataRemainExplicit(t *testing.T) {
	raw := scanRaw(`{"valid":{"state":"complete","ts":1700000000},"unknown":{"state":"idle","ts":1700000000},"time":{"state":"queued","ts":null},"duplicate":{"state":"queued","state":"stopped","ts":1700000000},"pending":{"state":"queued","ts":1700000000,"pendingHosts":null},"results":{"state":"complete","ts":1700000000,"results":null},"end":{"state":"stopped","ts":1700000000,"ets":1699999999}}`)
	raw.Status = "SECRET-STATUS"
	raw.LastCompletedText = "SECRET-TIME"
	result, err := Normalize(raw, time.Now())
	if err != nil || result.TasksComplete || len(result.Tasks) != 1 || result.Omitted != 6 || result.InvalidTasks != 6 || result.InvalidMetadata != 2 || result.Status != "" || result.LastCompleted != nil {
		t.Fatalf("invalid omitted %v %+v", err, result)
	}
}
func TestTaskIdentityStableAcrossStateUpdatesButNotTaskReuse(t *testing.T) {
	first, _ := Normalize(scanRaw(`{"same":{"state":"queued","ts":1700000000}}`), time.Now())
	next, _ := Normalize(scanRaw(`{"same":{"state":"complete","ts":1700000000,"ets":1700000001}}`), time.Now())
	reused, _ := Normalize(scanRaw(`{"same":{"state":"queued","ts":1700000002}}`), time.Now())
	if first.Tasks[0].ID != next.Tasks[0].ID || first.Tasks[0].ID == reused.Tasks[0].ID {
		t.Fatal("task identity changed across lifecycle or reused across generations")
	}
}

type fixtureReader struct {
	calls int
	raw   Raw
	err   error
}

func (r *fixtureReader) Read(context.Context) (Raw, error) { r.calls++; return r.raw, r.err }
func TestCaptureErrorsAndForgedCompleteness(t *testing.T) {
	reader := &fixtureReader{raw: scanRaw(`{}`)}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Capture(ctx, reader, time.Now()); !errors.Is(err, ErrUnavailable) || reader.calls != 0 {
		t.Fatal("canceled capture read source")
	}
	reader.err = errors.New("SECRET source error")
	if _, err := Capture(context.Background(), reader, time.Now()); err != ErrUnavailable {
		t.Fatal("source error leaked")
	}
	reader.err = ErrMalformed
	if _, err := Capture(context.Background(), reader, time.Now()); err != ErrMalformed {
		t.Fatal("malformed classification lost")
	}
	good, _ := Normalize(scanRaw(`{"x":{"state":"queued","ts":1700000000}}`), time.Now())
	for _, mutate := range []func(*Snapshot){func(s *Snapshot) { s.TasksComplete = false }, func(s *Snapshot) { s.TaskRows = nil }, func(s *Snapshot) { s.Tasks[0].ID = "RAW" }, func(s *Snapshot) { s.Status = "SECRET" }, func(s *Snapshot) { s.Tasks[0].Scope = "all" }, func(s *Snapshot) { s.Tasks[0].Scope = "device"; s.Tasks[0].Device = "SECRET" }} {
		copy := good
		copy.Tasks = append([]Task{}, good.Tasks...)
		mutate(&copy)
		if copy.Validate() == nil {
			t.Fatal("forged snapshot accepted")
		}
	}
}

func TestStoredCompletionRequiresTheSourceIntegerEncoding(t *testing.T) {
	for _, text := range []string{"+1", "-0", "1.5", "1e3", " 1700000000"} {
		raw := scanRaw(`{}`)
		raw.LastCompletedText = text
		snapshot, err := Normalize(raw, time.Now())
		if err != nil || snapshot.LastCompleted != nil || snapshot.InvalidMetadata != 1 || !snapshot.TasksComplete {
			t.Fatalf("non-source timestamp became known: %q %v %+v", text, err, snapshot)
		}
	}
}

package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"fireproxy/pkg/agentws"
)

func TestServiceLogsInsertQueryPrune(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.db")
	p, err := OpenPersist(path, 90)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	if p.LogRetentionDays() != 7 {
		t.Fatalf("default retention %d", p.LogRetentionDays())
	}
	now := time.Now().Unix()
	err = p.InsertLogLines([]agentws.LogLine{
		{TS: now - 10, Source: "unbound", Severity: "err", Line: "boom"},
		{TS: now - 5, Source: "dnsmasq", Severity: "warn", Line: "[ACL][Blocked] x"},
		{TS: now - 8*24*3600, Source: "firerouter", Severity: "err", Line: "old"},
	})
	if err != nil {
		t.Fatal(err)
	}
	all, err := p.QueryLogs(now-3600, now, "", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("got %d %+v", len(all), all)
	}
	only, err := p.QueryLogs(now-3600, now, "unbound", "boom", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(only) != 1 || only[0].Source != "unbound" {
		t.Fatalf("%+v", only)
	}
	if err := p.SetLogRetentionDays(1); err != nil {
		t.Fatal(err)
	}
	if p.LogRetentionDays() != 1 {
		t.Fatal("set failed")
	}
}

func TestLogEventReplayAndLegacyMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	_, err = db.Exec(`CREATE TABLE service_logs (id INTEGER PRIMARY KEY AUTOINCREMENT, ts INTEGER NOT NULL, source TEXT NOT NULL, severity TEXT NOT NULL DEFAULT '', line TEXT NOT NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	// Existing identical records lack identity and must survive migration.
	for i := 0; i < 2; i++ {
		if _, err := db.Exec(`INSERT INTO service_logs(ts,source,line) VALUES(?, 'unbound', 'same')`, now); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()
	p, err := OpenPersist(path, 90)
	if err != nil {
		t.Fatal(err)
	}
	batch := []agentws.LogLine{
		{TS: now, Source: "unbound", Line: "same", EventID: "cursor-1"},
		{TS: now, Source: "unbound", Line: "same", EventID: "cursor-2"},
		{TS: now, Source: "dnsmasq", Line: "same", EventID: "cursor-1"},
	}
	for i := 0; i < 2; i++ {
		if err := p.InsertLogLines(batch); err != nil {
			t.Fatal(err)
		}
	}
	_ = p.Close()
	// Reopening exercises idempotent schema migration and persisted identities.
	p, err = OpenPersist(path, 90)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.InsertLogLines(batch); err != nil {
		t.Fatal(err)
	}
	rows, err := p.QueryLogs(now-1, now+1, "", "", 100)
	if err != nil || len(rows) != 5 {
		t.Fatalf("want two legacy + three distinct source events, got %+v %v", rows, err)
	}
}

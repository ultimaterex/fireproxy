package fwapp

import (
	"context"
	"errors"
	"fireproxy/server/internal/mspalarms"
	"testing"
	"time"
)

type mspReader func(context.Context, string, string, string, time.Time) (mspalarms.Capture, error)

func (f mspReader) Capture(c context.Context, g, p, s string, n time.Time) (mspalarms.Capture, error) {
	return f(c, g, p, s, n)
}
func TestMSPAlarmsPairingBoundAndRechecked(t *testing.T) {
	for _, change := range []string{"none", "pairing", "provider", "gid", "invalid"} {
		t.Run(change, func(t *testing.T) {
			s, _ := pairedMutateService(t)
			creds, _, _ := s.vault.Load()
			creds.Gid = "12345678-1234-1234-1234-123456789abc"
			s.vault.Save(creds)
			calls := 0
			s.SetMSPAlarmReader(mspReader(func(_ context.Context, g, p, st string, n time.Time) (mspalarms.Capture, error) {
				calls++
				if g != creds.Gid || p != "24h" || st != "active" {
					t.Fatal("unbound query")
				}
				out := mspalarms.Capture{Source: mspalarms.Source, Coverage: mspalarms.Coverage, Period: p, State: st, Begin: n.Unix() - 86400, End: n.Unix(), Alarms: []mspalarms.Alarm{}, Pages: 1, TraversalComplete: true, StartedAt: n.UTC().Format(time.RFC3339Nano), ReadAt: n.UTC().Format(time.RFC3339Nano), MaxRecords: mspalarms.MaxRecords, MaxPages: mspalarms.MaxPages}
				switch change {
				case "pairing":
					s.mu.Lock()
					s.pairGeneration++
					s.mu.Unlock()
				case "provider":
					s.SetMSPAlarmReader(nil)
				case "gid":
					creds.Gid = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
					s.vault.Save(creds)
				case "invalid":
					out.SourceRows = 1
				}
				return out, nil
			}))
			out, e := s.GetMSPAlarms(context.Background(), "24h", "active")
			if change == "none" {
				if e != nil || !out.TraversalComplete {
					t.Fatal(out, e)
				}
			} else if e == nil || out.Source != "" {
				t.Fatal("stale or malformed capture survived", out, e)
			}
			if calls != 1 {
				t.Fatal(calls)
			}
		})
	}
}
func TestMSPAlarmsUnavailableAndInvalidDoNotRead(t *testing.T) {
	s, _ := pairedMutateService(t)
	if _, e := s.GetMSPAlarms(context.Background(), "24h", "active"); !errors.Is(e, mspalarms.ErrUnconfigured) {
		t.Fatal(e)
	}
	s.SetMSPAlarmReader(mspReader(func(context.Context, string, string, string, time.Time) (mspalarms.Capture, error) {
		t.Fatal("invalid query or gid read source")
		return mspalarms.Capture{}, nil
	}))
	if _, e := s.GetMSPAlarms(context.Background(), "all", "active"); !errors.Is(e, mspalarms.ErrInvalid) {
		t.Fatal(e)
	}
	if _, e := s.GetMSPAlarms(context.Background(), "24h", "active"); !errors.Is(e, ErrNotPaired) {
		t.Fatal(e)
	}
}

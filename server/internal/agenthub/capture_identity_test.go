package agenthub

import (
	"context"
	"errors"
	"testing"
	"time"

	"fireproxy/pkg/agentws"
	"fireproxy/pkg/eventread"
	"fireproxy/pkg/scantasks"
	"fireproxy/pkg/sourceidentity"
)

func TestCaptureIdentityCapabilityRequiresMetadataAndOldAgentsStayUnbound(t *testing.T) {
	for _, kind := range []string{"event", "scan"} {
		for _, advertised := range []bool{false, true} {
			for _, present := range []bool{false, true} {
				t.Run(kind+map[bool]string{false: "/old", true: "/new"}[advertised]+map[bool]string{false: "/missing", true: "/present"}[present], func(t *testing.T) {
					h, url := newFlowHub(t)
					conn := connectEventAgent(t, h, url, true)
					hello := &agentws.Hello{Host: "binding-test", EventSnapshotV1: true, ScanTasksV1: true, EventSourceIdentityV1: advertised, ScanSourceIdentityV1: advertised}
					if err := conn.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: hello}); err != nil {
						t.Fatal(err)
					}
					deadline := time.Now().Add(time.Second)
					for h.Info().Host != "binding-test" && time.Now().Before(deadline) {
						time.Sleep(time.Millisecond)
					}
					if h.Info().Host != "binding-test" {
						t.Fatal("hello not processed")
					}
					identity := func(at int64) *sourceidentity.Snapshot {
						if !present {
							return nil
						}
						return &sourceidentity.Snapshot{Source: sourceidentity.Source, CapturedAt: at, State: "missing"}
					}
					if kind == "event" {
						done := startEventQuery(h, context.Background())
						request := readEventRequest(t, conn)
						reply := eventResult(t, request)
						reply.Snapshot.SourceIdentity = identity(reply.Snapshot.CapturedAt)
						if err := conn.WriteJSON(agentws.Envelope{Type: agentws.TypeEventResult, EventResult: reply}); err != nil {
							t.Fatal(err)
						}
						out := <-done
						if advertised && !present {
							if !errors.Is(out.err, eventread.ErrMalformed) {
								t.Fatalf("missing advertised identity: %v", out.err)
							}
							return
						}
						if out.err != nil || (out.snapshot.SourceIdentity != nil) != (advertised && present) {
							t.Fatalf("event capability boundary %+v", out)
						}
					} else {
						done := beginScan(h, context.Background())
						request := scanRequest(t, conn)
						snapshot := hubScanFixture(t)
						snapshot.SourceIdentity = identity(snapshot.CapturedAt)
						if err := conn.WriteJSON(agentws.Envelope{Type: agentws.TypeScanTasksResult, ScanTasksResult: &agentws.ScanTasksResult{ID: request.ID, Snapshot: &snapshot}}); err != nil {
							t.Fatal(err)
						}
						out := <-done
						if advertised && !present {
							if !errors.Is(out.err, scantasks.ErrMalformed) {
								t.Fatalf("missing advertised identity: %v", out.err)
							}
							return
						}
						if out.err != nil || (out.s.SourceIdentity != nil) != (advertised && present) {
							t.Fatalf("scan capability boundary %+v", out)
						}
					}
				})
			}
		}
	}
}

package wsclient

import (
	"context"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/eventread"
	"fireproxy/pkg/flowread"
	"github.com/gorilla/websocket"
	"strings"
	"testing"
	"time"
)

type clientEventFixtureReader struct{}

func (clientEventFixtureReader) Read(context.Context, eventread.Query) (eventread.RawFeed, error) {
	score := float64(time.Now().UnixMilli() - 1000)
	return eventread.RawFeed{Key: "event:log", Exists: true, Retained: 1, WindowCount: 1, Oldest: &score, Newest: &score, Rows: []eventread.Member{{Score: score, Value: `{"event_type":"state","state_type":"wan_conn","state_value":0,"private":"SECRET"}`}}}, nil
}
func clientEventRequest() agentws.EventRead {
	return agentws.EventRead{ID: strings.Repeat("a", 32), Query: eventread.Query{Source: "system", Scope: "retained"}}
}
func readClientEventReply(t *testing.T, conn *websocket.Conn) *agentws.EventResult {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	var reply agentws.Envelope
	if err := conn.ReadJSON(&reply); err != nil {
		t.Fatal(err)
	}
	if reply.Type != agentws.TypeEventResult || reply.EventResult == nil {
		t.Fatal("wrong response kind")
	}
	return reply.EventResult
}
func TestClientRetainedEventReplyIsBoundedAndCorrelated(t *testing.T) {
	client, conn, peer := clientFlowPair(t)
	request := clientEventRequest()
	calls := 0
	client.ReadEvents = func(ctx context.Context, q eventread.Query) (eventread.Snapshot, error) {
		calls++
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 8*time.Second {
			t.Fatal("unbounded source read")
		}
		return eventread.Capture(ctx, clientEventFixtureReader{}, q, time.Now())
	}
	client.readEvents(context.Background(), conn, request)
	reply := readClientEventReply(t, peer)
	if calls != 1 || reply.ID != request.ID || reply.Error != "" || reply.Snapshot == nil || reply.Snapshot.Validate(request.Query) != nil || client.eventBusy {
		t.Fatalf("event reply %+v", reply)
	}
	if eventread.MaxTransportBytes+4096 > flowread.MaxTransportBytes {
		t.Fatal("typed result leaves no envelope headroom")
	}
}

func TestClientRetainedEventCancelledReadCannotPublishSuccess(t *testing.T) {
	client, conn, peer := clientFlowPair(t)
	request := clientEventRequest()
	client.ReadEvents = func(_ context.Context, q eventread.Query) (eventread.Snapshot, error) {
		return eventread.Capture(context.Background(), clientEventFixtureReader{}, q, time.Now())
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client.readEvents(ctx, conn, request)
	reply := readClientEventReply(t, peer)
	if reply.Error != "unavailable" || reply.Snapshot != nil {
		t.Fatalf("cancelled read published a successful snapshot: %+v", reply)
	}
}
func TestClientRetainedEventErrorsStayExplicit(t *testing.T) {
	for _, kind := range []string{"unsupported", "busy", "unavailable", "limit", "invalid", "incomplete"} {
		t.Run(kind, func(t *testing.T) {
			client, conn, peer := clientFlowPair(t)
			request := clientEventRequest()
			switch kind {
			case "busy":
				client.eventBusy = true
				client.ReadEvents = func(context.Context, eventread.Query) (eventread.Snapshot, error) {
					t.Fatal("busy source called")
					return eventread.Snapshot{}, nil
				}
			case "unavailable":
				client.ReadEvents = func(context.Context, eventread.Query) (eventread.Snapshot, error) {
					return eventread.Snapshot{}, eventread.ErrUnavailable
				}
			case "limit":
				client.ReadEvents = func(context.Context, eventread.Query) (eventread.Snapshot, error) {
					return eventread.Snapshot{}, eventread.ErrLimit
				}
			case "invalid":
				request.Query.Source = "arbitrary:key"
				client.ReadEvents = func(context.Context, eventread.Query) (eventread.Snapshot, error) {
					t.Fatal("invalid query reached source")
					return eventread.Snapshot{}, nil
				}
			case "incomplete":
				client.ReadEvents = func(context.Context, eventread.Query) (eventread.Snapshot, error) {
					return eventread.Snapshot{}, errors.New("SECRET raw source error")
				}
			}
			client.readEvents(context.Background(), conn, request)
			reply := readClientEventReply(t, peer)
			if reply.Error != kind || reply.Snapshot != nil {
				t.Fatalf("error became partial result %+v", reply)
			}
		})
	}
}
func TestClientRetainedEventStaleConnectionCannotPublish(t *testing.T) {
	client, conn, peer := clientFlowPair(t)
	request := clientEventRequest()
	client.ReadEvents = func(ctx context.Context, q eventread.Query) (eventread.Snapshot, error) {
		client.mu.Lock()
		client.conn = nil
		client.mu.Unlock()
		return eventread.Capture(ctx, clientEventFixtureReader{}, q, time.Now())
	}
	client.readEvents(context.Background(), conn, request)
	_ = peer.SetReadDeadline(time.Now().Add(25 * time.Millisecond))
	if _, _, err := peer.ReadMessage(); err == nil {
		t.Fatal("replaced connection published an event result")
	}
}

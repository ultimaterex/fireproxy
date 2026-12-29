package wsclient

import (
	"context"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/flowread"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type clientFlowFixtureReader struct{}

func (clientFlowFixtureReader) Read(_ context.Context, feeds []flowread.Feed, q flowread.Query) ([]flowread.RawFeed, error) {
	score := float64(q.End-1000) / 1000
	return []flowread.RawFeed{{Key: feeds[0].Key, Exists: true, Retained: 1, WindowCount: 1, Oldest: &score, Rows: []flowread.Member{{Score: score, Value: `{"mac":"02:00:00:00:00:01","sh":"192.0.2.1","dh":"203.0.113.1","lh":"192.0.2.1","ob":0,"rb":10}`}}}}, nil
}
func clientFlowPair(t *testing.T) (*Client, *websocket.Conn, *websocket.Conn) {
	t.Helper()
	accepted := make(chan *websocket.Conn, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err == nil {
			accepted <- conn
		}
	}))
	t.Cleanup(server.Close)
	clientConn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	serverConn := <-accepted
	t.Cleanup(func() { _ = clientConn.Close(); _ = serverConn.Close() })
	return &Client{conn: clientConn}, clientConn, serverConn
}
func clientFlowRequest() agentws.FlowRead {
	end := time.Now().UnixMilli()
	return agentws.FlowRead{ID: strings.Repeat("a", 32), Query: flowread.Query{Scope: "network", Outcome: "observed", Begin: end - 60000, End: end}}
}
func readClientFlowReply(t *testing.T, conn *websocket.Conn) *agentws.FlowResult {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	var reply agentws.Envelope
	if err := conn.ReadJSON(&reply); err != nil {
		t.Fatal(err)
	}
	if reply.Type != agentws.TypeFlowResult || reply.FlowResult == nil {
		t.Fatal("unexpected response")
	}
	return reply.FlowResult
}
func TestClientFlowReplyIsBoundedTypedAndCorrelated(t *testing.T) {
	client, conn, peer := clientFlowPair(t)
	calls := 0
	request := clientFlowRequest()
	client.ReadFlows = func(ctx context.Context, q flowread.Query) (flowread.Snapshot, error) {
		calls++
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 8*time.Second {
			t.Fatal("source read has no deadline")
		}
		return flowread.Capture(ctx, clientFlowFixtureReader{}, q, time.Now())
	}
	client.readFlows(context.Background(), conn, request)
	reply := readClientFlowReply(t, peer)
	if calls != 1 || reply.ID != request.ID || reply.Error != "" || reply.Snapshot == nil || reply.Snapshot.Validate(request.Query) != nil {
		t.Fatalf("invalid reply %+v", reply)
	}
	if client.flowBusy {
		t.Fatal("source busy flag leaked")
	}
}
func TestClientFlowRejectsInvalidBusyUnsupportedAndMalformed(t *testing.T) {
	for _, kind := range []string{"invalid", "busy", "unsupported", "malformed", "error"} {
		t.Run(kind, func(t *testing.T) {
			client, conn, peer := clientFlowPair(t)
			request := clientFlowRequest()
			calls := 0
			client.ReadFlows = func(ctx context.Context, q flowread.Query) (flowread.Snapshot, error) {
				calls++
				if kind == "error" {
					return flowread.Snapshot{}, errors.New("SECRET transport error")
				}
				snapshot, err := flowread.Capture(ctx, clientFlowFixtureReader{}, q, time.Now())
				snapshot.RawCount = 0
				return snapshot, err
			}
			expected := "incomplete"
			switch kind {
			case "invalid":
				request.Query.Scope = "arbitrary-redis-key"
				expected = "invalid"
			case "busy":
				client.flowBusy = true
				expected = "busy"
			case "unsupported":
				client.ReadFlows = nil
				expected = "unsupported"
			}
			client.readFlows(context.Background(), conn, request)
			reply := readClientFlowReply(t, peer)
			if reply.Error != expected || reply.Snapshot != nil || strings.Contains(reply.Error, "SECRET") {
				t.Fatalf("unsafe reply %+v", reply)
			}
			if (kind == "invalid" || kind == "busy" || kind == "unsupported") && calls != 0 {
				t.Fatal("rejected request touched source")
			}
		})
	}
}
func TestClientFlowDoesNotReadForReplacedConnection(t *testing.T) {
	client, conn, _ := clientFlowPair(t)
	calls := 0
	client.ReadFlows = func(context.Context, flowread.Query) (flowread.Snapshot, error) {
		calls++
		return flowread.Snapshot{}, nil
	}
	client.conn = nil
	client.readFlows(context.Background(), conn, clientFlowRequest())
	if calls != 0 {
		t.Fatal("stale request read current source")
	}
}

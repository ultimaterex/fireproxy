package agenthub

import (
	"context"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/flowread"
	"fireproxy/server/internal/auth"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type flowFixtureReader struct{}

func (flowFixtureReader) Read(_ context.Context, feeds []flowread.Feed, _ flowread.Query) ([]flowread.RawFeed, error) {
	score := float64(time.Now().UnixMilli()-1000) / 1000
	out := []flowread.RawFeed{}
	for _, feed := range feeds {
		raw := `{"mac":"02:00:00:00:00:01","sh":"192.0.2.1","dh":"203.0.113.2","lh":"192.0.2.1","ob":1,"rb":2}`
		if feed.Outcome == "blocked" {
			raw = `{"mac":"02:00:00:00:00:01","sh":"192.0.2.1","type":"dns","dn":"synthetic.invalid"}`
		}
		out = append(out, flowread.RawFeed{Key: feed.Key, Exists: true, Retained: 1, WindowCount: 1, Oldest: &score, Rows: []flowread.Member{{Value: raw, Score: score}}})
	}
	return out, nil
}
func flowQueryFixture() flowread.Query {
	end := time.Now().UnixMilli()
	return flowread.Query{Scope: "network", Outcome: "all", Begin: end - 60000, End: end}
}
func flowResultFixture(t *testing.T, request *agentws.FlowRead) *agentws.FlowResult {
	t.Helper()
	snapshot, err := flowread.Capture(context.Background(), flowFixtureReader{}, request.Query, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return &agentws.FlowResult{ID: request.ID, Snapshot: &snapshot}
}
func newFlowHub(t *testing.T) (*Hub, string) {
	t.Helper()
	h := &Hub{Auth: auth.StaticToken("synthetic-agent-token")}
	server := httptest.NewServer(http.HandlerFunc(h.ServeWS))
	t.Cleanup(server.Close)
	return h, "ws" + strings.TrimPrefix(server.URL, "http")
}
func connectFlowAgent(t *testing.T, h *Hub, url string, capable bool) *websocket.Conn {
	t.Helper()
	previousGeneration := h.ConnectionGeneration()
	header := http.Header{"Authorization": []string{"Bearer synthetic-agent-token"}}
	conn, _, err := websocket.DefaultDialer.Dial(url, header)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err = conn.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: &agentws.Hello{Host: "synthetic", FlowSnapshotV1: capable}}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if h.ConnectionGeneration() > previousGeneration && h.Info().Online && h.Info().Host == "synthetic" && h.Info().FlowSnapshotV1 == capable {
			return conn
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("hello not applied")
	return nil
}

type flowQueryResult struct {
	snapshot   flowread.Snapshot
	generation uint64
	err        error
}

func startFlowQuery(h *Hub, ctx context.Context, q flowread.Query) <-chan flowQueryResult {
	result := make(chan flowQueryResult, 1)
	go func() {
		snapshot, generation, err := h.QueryFlows(ctx, q)
		result <- flowQueryResult{snapshot, generation, err}
	}()
	return result
}
func receiveFlowRequest(t *testing.T, conn *websocket.Conn) *agentws.FlowRead {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	var env agentws.Envelope
	if err := conn.ReadJSON(&env); err != nil {
		t.Fatal(err)
	}
	if env.Type != agentws.TypeFlowRead || env.FlowRead == nil || len(env.FlowRead.ID) != 32 {
		t.Fatal("unexpected request")
	}
	return env.FlowRead
}
func sendFlowResult(t *testing.T, conn *websocket.Conn, result *agentws.FlowResult) {
	t.Helper()
	if err := conn.WriteJSON(agentws.Envelope{Type: agentws.TypeFlowResult, FlowResult: result}); err != nil {
		t.Fatal(err)
	}
}
func TestAgentFlowCapabilityAndCorrelatedSnapshot(t *testing.T) {
	h, url := newFlowHub(t)
	if _, _, err := h.QueryFlows(context.Background(), flowQueryFixture()); !errors.Is(err, ErrFlowOffline) {
		t.Fatal("offline capability")
	}
	conn := connectFlowAgent(t, h, url, true)
	q := flowQueryFixture()
	done := startFlowQuery(h, context.Background(), q)
	request := receiveFlowRequest(t, conn)
	reply := flowResultFixture(t, request)
	wrong := *reply
	wrong.ID = strings.Repeat("f", 32)
	sendFlowResult(t, conn, &wrong)
	sendFlowResult(t, conn, reply)
	result := <-done
	if result.err != nil || result.generation == 0 || len(result.snapshot.Records) != 2 || result.snapshot.Query != q {
		t.Fatalf("reply %+v", result)
	}
}
func TestOldAgentFlowCapabilityDoesNotReceiveQuery(t *testing.T) {
	h, url := newFlowHub(t)
	_ = connectFlowAgent(t, h, url, false)
	if _, _, err := h.QueryFlows(context.Background(), flowQueryFixture()); !errors.Is(err, ErrFlowUnsupported) {
		t.Fatal("old agent assumed snapshot support")
	}
}
func TestAgentFlowBusyTimeoutAndLateReply(t *testing.T) {
	h, url := newFlowHub(t)
	conn := connectFlowAgent(t, h, url, true)
	q := flowQueryFixture()
	ctx, cancel := context.WithCancel(context.Background())
	first := startFlowQuery(h, ctx, q)
	request := receiveFlowRequest(t, conn)
	if _, _, err := h.QueryFlows(context.Background(), q); !errors.Is(err, ErrFlowBusy) {
		t.Fatal("concurrent request replaced waiter")
	}
	cancel()
	if result := <-first; !errors.Is(result.err, ErrFlowTimeout) {
		t.Fatal("cancel not bounded")
	}
	sendFlowResult(t, conn, flowResultFixture(t, request))
	second := startFlowQuery(h, context.Background(), q)
	next := receiveFlowRequest(t, conn)
	if next.ID == request.ID {
		t.Fatal("request identity reused")
	}
	select {
	case <-second:
		t.Fatal("late reply completed replacement request")
	case <-time.After(15 * time.Millisecond):
	}
	sendFlowResult(t, conn, flowResultFixture(t, next))
	if result := <-second; result.err != nil {
		t.Fatal(result.err)
	}
}
func TestAgentFlowReconnectCannotCompleteNewWaiter(t *testing.T) {
	h, url := newFlowHub(t)
	old := connectFlowAgent(t, h, url, true)
	h.mu.Lock()
	oldServer := h.conn
	h.mu.Unlock()
	first := startFlowQuery(h, context.Background(), flowQueryFixture())
	_ = receiveFlowRequest(t, old)
	conn := connectFlowAgent(t, h, url, true)
	if result := <-first; !errors.Is(result.err, ErrFlowOffline) {
		t.Fatal("replaced connection remained valid", result.err)
	}
	second := startFlowQuery(h, context.Background(), flowQueryFixture())
	request := receiveFlowRequest(t, conn)
	h.acceptFlow(oldServer, flowResultFixture(t, request))
	h.failFlow(oldServer)
	select {
	case <-second:
		t.Fatal("old connection affected new request")
	case <-time.After(15 * time.Millisecond):
	}
	sendFlowResult(t, conn, flowResultFixture(t, request))
	if result := <-second; result.err != nil || result.generation != h.ConnectionGeneration() {
		t.Fatal("new connection failed", result.err)
	}
}
func TestAgentFlowRejectsUnknownErrorsAndMalformedPopulation(t *testing.T) {
	for _, kind := range []string{"error", "partial"} {
		t.Run(kind, func(t *testing.T) {
			h, url := newFlowHub(t)
			conn := connectFlowAgent(t, h, url, true)
			done := startFlowQuery(h, context.Background(), flowQueryFixture())
			request := receiveFlowRequest(t, conn)
			reply := flowResultFixture(t, request)
			if kind == "error" {
				reply.Error = "SECRET transport contents"
			} else {
				reply.Snapshot.Records = reply.Snapshot.Records[:1]
			}
			sendFlowResult(t, conn, reply)
			result := <-done
			if !errors.Is(result.err, flowread.ErrMalformed) || strings.Contains(result.err.Error(), "SECRET") {
				t.Fatal("untrusted reply accepted")
			}
		})
	}
}

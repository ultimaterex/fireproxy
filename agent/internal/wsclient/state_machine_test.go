package wsclient

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"fireproxy/agent/internal/agentevents"
	"fireproxy/agent/internal/svclogs"
	"fireproxy/pkg/agentws"
	"github.com/gorilla/websocket"
)

func TestRunResetsBackoffAfterHealthySession(t *testing.T) {
	var attempts atomic.Int32
	var mu sync.Mutex
	var dialTimes []time.Time
	enough := make(chan struct{})

	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		mu.Lock()
		dialTimes = append(dialTimes, time.Now())
		mu.Unlock()
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		switch n {
		case 1, 2:
			// Short-lived sessions (< healthyThreshold): backoff grows 15ms -> 30ms.
			return
		case 3:
			// Healthy session (>= 60ms): backoff must reset to 15ms on disconnect.
			time.Sleep(80 * time.Millisecond)
			return
		case 4:
			close(enough)
			<-r.Context().Done()
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c := &Client{
		URL:                     "ws" + strings.TrimPrefix(srv.URL, "http"),
		InitialBackoff:          15 * time.Millisecond,
		MaxBackoff:              200 * time.Millisecond,
		HealthySessionThreshold: 60 * time.Millisecond,
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Run(ctx)
	}()

	select {
	case <-enough:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("timed out waiting for reconnect attempts")
	}
	cancel()
	<-done

	mu.Lock()
	defer mu.Unlock()
	if len(dialTimes) < 4 {
		t.Fatalf("expected at least 4 dial attempts, got %d", len(dialTimes))
	}
	// Disconnect of attempt 3 was ~80ms after dialTimes[2]; gap from disconnect to dialTimes[3]
	// should be ~15ms (reset), well under the 60ms it would have been without reset.
	gapAfterHealthy := dialTimes[3].Sub(dialTimes[2]) - 80*time.Millisecond
	if gapAfterHealthy > 50*time.Millisecond {
		t.Fatalf("backoff did not reset after healthy session: post-disconnect gap=%s", gapAfterHealthy)
	}
}

func TestSessionDisconnectCancelsFlushAgentEvents(t *testing.T) {
	c, conn, peer := clientFlowPair(t)
	evPath := filepath.Join(t.TempDir(), "events.jsonl")
	evStore := &agentevents.Store{Path: evPath}
	if err := evStore.Append("test", "detail"); err != nil {
		t.Fatal(err)
	}
	c.Events = evStore

	sessionCtx, sessionCancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.flushAgentEvents(sessionCtx, conn)
	}()

	// Wait for the AgentEvents frame to arrive at peer.
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	var env agentws.Envelope
	if err := peer.ReadJSON(&env); err != nil || env.Type != agentws.TypeAgentEvents {
		t.Fatalf("expected agent.events frame, got %+v err=%v", env, err)
	}

	// Simulate disconnect cancelling sessionCtx without sending ACK.
	sessionCancel()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("flushAgentEvents blocked instead of cancelling on session disconnect")
	}

	pending, err := evStore.Pending()
	if err != nil || len(pending) != 1 {
		t.Fatalf("unacked event should remain pending, got %+v err=%v", pending, err)
	}
}

func TestStartLiveAtomicHandoffBlocksHourlySyncWithoutClosingConn(t *testing.T) {
	c, conn, peer := clientFlowPair(t)
	inAnchor := make(chan struct{})
	releaseAnchor := make(chan struct{})
	c.ReadJournalAnchor = func(context.Context) (string, error) {
		close(inAnchor)
		<-releaseAnchor
		return "synthetic-anchor", nil
	}
	path := filepath.Join(t.TempDir(), "acl.log")
	if err := os.WriteFile(path, []byte("[ACL][Blocked] line1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &svclogs.CursorStore{Journal: map[string]string{}}
	c.Collector = &svclogs.Collector{Store: store, Units: map[string]string{}, ACL: &svclogs.ACLFileReader{Path: path}}
	c.Follow = &svclogs.Follow{Store: store, ACL: &svclogs.ACLFileReader{Path: path}}
	c.liveGeneration = 1

	done := make(chan struct{})
	go func() {
		defer close(done)
		c.startLive(conn, 0, 1)
	}()

	<-inAnchor
	// While startLive is in modeLiveStarting, syncOnce must be rejected as busy
	// and must not cause startLive to close the connection.
	if err := c.syncOnce(conn, 0, ""); err == nil {
		t.Fatal("expected syncOnce to be rejected during modeLiveStarting")
	}
	close(releaseAnchor)

	// ACK the seed batch and completion marker.
	for i := 0; i < 2; i++ {
		batch := delivery(t, peer)
		c.acceptLogsAck(conn, batch.ID)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("startLive did not finish")
	}
	defer c.Follow.Stop()

	c.mu.Lock()
	mode := c.logMode
	c.mu.Unlock()
	if mode != modeLive {
		t.Fatalf("expected modeLive after startLive, got %v", mode)
	}
	// Verify connection is still open by writing a heartbeat.
	if err := c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeHeartbeat}); err != nil {
		t.Fatalf("connection was unexpectedly closed during live handoff: %v", err)
	}
}

func TestOverlappingAgentUpdateFramesIgnored(t *testing.T) {
	upgrader := websocket.Upgrader{}
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		// Read hello
		_, _, _ = c.ReadMessage()
		frame, _ := json.Marshal(agentws.Envelope{
			Type:        agentws.TypeAgentUpdate,
			AgentUpdate: &agentws.AgentUpdate{Version: "1.0.1", URL: "http://example/bin", SHA256: "abc"},
		})
		_ = c.WriteMessage(websocket.TextMessage, frame)
		<-started
		// Send overlapping update while first is still running.
		_ = c.WriteMessage(websocket.TextMessage, frame)
		time.Sleep(50 * time.Millisecond)
		close(release)
		<-r.Context().Done()
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c := &Client{
		URL:        "ws" + strings.TrimPrefix(srv.URL, "http"),
		SelfUpdate: true,
		OnUpdate: func(*agentws.AgentUpdate) {
			if calls.Add(1) == 1 {
				close(started)
				<-release
			}
		},
	}
	go c.Run(ctx)

	select {
	case <-release:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for update test")
	}
	time.Sleep(30 * time.Millisecond)
	cancel()
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected overlapping update to be ignored (calls=1), got %d", got)
	}
}

package agenthub

import (
	"fireproxy/pkg/agentws"
	"fireproxy/server/internal/auth"
	"fireproxy/server/internal/loghub"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func liveDial(t *testing.T, url string, agent bool) *websocket.Conn {
	t.Helper()
	header := http.Header{}
	if agent {
		header.Set("Authorization", "Bearer t")
	}
	c, _, e := websocket.DefaultDialer.Dial("ws"+url[len("http"):], header)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { c.Close() })
	return c
}
func liveRead(c *websocket.Conn) <-chan agentws.Envelope {
	out := make(chan agentws.Envelope, 32)
	go func() {
		defer close(out)
		for {
			var env agentws.Envelope
			if c.ReadJSON(&env) != nil {
				return
			}
			out <- env
		}
	}()
	return out
}
func liveWait(t *testing.T, ch <-chan agentws.Envelope, match func(agentws.Envelope) bool) agentws.Envelope {
	t.Helper()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for {
		select {
		case env, ok := <-ch:
			if !ok {
				t.Fatal("socket closed before expected event")
			}
			if match(env) {
				return env
			}
		case <-timer.C:
			t.Fatal("missing websocket event")
		}
	}
}
func liveNoCommand(t *testing.T, ch <-chan agentws.Envelope) {
	t.Helper()
	select {
	case env, ok := <-ch:
		if ok {
			t.Fatalf("unexpected command %+v", env)
		}
	case <-time.After(80 * time.Millisecond):
	}
}
func TestLiveReconnectRetainsViewerDemandAndGuardsStaleCallbacks(t *testing.T) {
	ui := &loghub.Hub{}
	h := &Hub{Auth: auth.StaticToken("t"), UI: ui}
	ui.OnFirst = func() { _ = h.StartLive() }
	ui.OnEmpty = func() { _ = h.StopLive() }
	mux := http.NewServeMux()
	mux.HandleFunc("/agent", h.ServeWS)
	mux.HandleFunc("/viewer", ui.ServeWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	viewer := liveDial(t, srv.URL+"/viewer", false)
	statuses := liveRead(viewer)
	liveWait(t, statuses, func(e agentws.Envelope) bool { return e.LogsStatus != nil && e.LogsStatus.Error == "agent_offline" })
	agent := liveDial(t, srv.URL+"/agent", true)
	commands := liveRead(agent)
	agent.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: &agentws.Hello{}})
	liveWait(t, commands, func(e agentws.Envelope) bool { return e.Type == agentws.TypeLogsLiveStart })
	liveWait(t, statuses, func(e agentws.Envelope) bool { return e.LogsStatus != nil && e.LogsStatus.Live })
	secondViewer := liveDial(t, srv.URL+"/viewer", false)
	replay := liveRead(secondViewer)
	liveWait(t, replay, func(e agentws.Envelope) bool { return e.LogsStatus != nil && e.LogsStatus.Live })
	secondViewer.Close()
	if e := h.StopLive(); e != nil {
		t.Fatal(e)
	}
	if e := h.StartLive(); e != nil {
		t.Fatal(e)
	}
	liveNoCommand(t, commands)
	agent.Close()
	liveWait(t, statuses, func(e agentws.Envelope) bool {
		return e.LogsStatus != nil && e.LogsStatus.Error == "agent_offline" && !e.LogsStatus.Live
	})
	replacement := liveDial(t, srv.URL+"/agent", true)
	next := liveRead(replacement)
	replacement.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: &agentws.Hello{}})
	liveWait(t, next, func(e agentws.Envelope) bool { return e.Type == agentws.TypeLogsLiveStart })
	liveWait(t, statuses, func(e agentws.Envelope) bool { return e.LogsStatus != nil && e.LogsStatus.Live })
	replacement.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: &agentws.Hello{}})
	liveNoCommand(t, next)
	viewer.Close()
	liveWait(t, next, func(e agentws.Envelope) bool { return e.Type == agentws.TypeLogsLiveStop })
	if e := h.StartLive(); e != nil {
		t.Fatal(e)
	}
	liveNoCommand(t, next)
}
func TestLiveDelayedFirstCannotRestartAfterLastViewerLeaves(t *testing.T) {
	ui := &loghub.Hub{}
	h := &Hub{Auth: auth.StaticToken("t"), UI: ui}
	gate := make(chan struct{})
	first := make(chan struct{})
	empty := make(chan struct{})
	ui.OnFirst = func() { close(first); go func() { <-gate; _ = h.StartLive() }() }
	ui.OnEmpty = func() { _ = h.StopLive(); close(empty) }
	mux := http.NewServeMux()
	mux.HandleFunc("/agent", h.ServeWS)
	mux.HandleFunc("/viewer", ui.ServeWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	agent := liveDial(t, srv.URL+"/agent", true)
	commands := liveRead(agent)
	agent.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: &agentws.Hello{}})
	liveNoCommand(t, commands)
	viewer := liveDial(t, srv.URL+"/viewer", false)
	<-first
	viewer.Close()
	select {
	case <-empty:
	case <-time.After(time.Second):
		t.Fatal("last viewer not removed")
	}
	close(gate)
	liveNoCommand(t, commands)
}
func TestLiveConnectionReplacementSuppressesOldDisconnectStatus(t *testing.T) {
	ui := &loghub.Hub{}
	h := &Hub{Auth: auth.StaticToken("t"), UI: ui}
	ui.OnFirst = func() { _ = h.StartLive() }
	ui.OnEmpty = func() { _ = h.StopLive() }
	mux := http.NewServeMux()
	mux.HandleFunc("/agent", h.ServeWS)
	mux.HandleFunc("/viewer", ui.ServeWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	viewer := liveDial(t, srv.URL+"/viewer", false)
	status := liveRead(viewer)
	first := liveDial(t, srv.URL+"/agent", true)
	a := liveRead(first)
	first.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: &agentws.Hello{}})
	liveWait(t, a, func(e agentws.Envelope) bool { return e.Type == agentws.TypeLogsLiveStart })
	liveWait(t, status, func(e agentws.Envelope) bool { return e.LogsStatus != nil && e.LogsStatus.Live })
	h.mu.Lock()
	old := h.conn
	h.mu.Unlock()
	second := liveDial(t, srv.URL+"/agent", true)
	b := liveRead(second)
	second.WriteJSON(agentws.Envelope{Type: agentws.TypeHello, Hello: &agentws.Hello{}})
	liveWait(t, b, func(e agentws.Envelope) bool { return e.Type == agentws.TypeLogsLiveStart })
	liveWait(t, status, func(e agentws.Envelope) bool { return e.LogsStatus != nil && e.LogsStatus.Live })
	if h.startLive(old) == nil {
		t.Fatal("stale connection resumed")
	}
	if h.ackLogs(old, "old-batch") == nil {
		t.Fatal("old delivery ACK targeted replacement")
	}
	liveNoCommand(t, b)
	select {
	case e := <-status:
		if e.LogsStatus != nil && e.LogsStatus.Error == "agent_offline" {
			t.Fatal("old disconnect marked current live offline")
		}
	case <-time.After(80 * time.Millisecond):
	}
}

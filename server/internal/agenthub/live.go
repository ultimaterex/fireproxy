package agenthub

import (
	"encoding/json"
	"fireproxy/pkg/agentws"
	"github.com/gorilla/websocket"
	"time"
)

// liveStatus preserves loghub->agenthub lock order and suppresses late status
// from a replaced connection or an obsolete subscriber callback.
func (h *Hub) liveStatus(c *websocket.Conn, live bool, reason string) {
	if h.UI == nil {
		return
	}
	h.UI.BroadcastStatusIf(&agentws.LogsStatus{Live: live, Error: reason}, func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.conn == c && (live && h.liveConn == c || !live && h.liveConn == nil)
	})
}
func (h *Hub) resumeLive(c *websocket.Conn) {
	if h.UI != nil {
		_ = h.startLive(c)
	}
}

// StartLive reconciles current viewer demand, including reconnects. Duplicate
// Hello/OnFirst callbacks produce at most one start per current connection.
func (h *Hub) StartLive() error { return h.startLive(nil) }
func (h *Hub) startLive(expected *websocket.Conn) error {
	var active *websocket.Conn
	send := func() error {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.conn == nil || !h.online {
			return errOffline
		}
		if expected != nil && expected != h.conn {
			return errOffline
		}
		active = h.conn
		if h.liveConn == active {
			return nil
		}
		if err := h.writeLiveLocked(active, agentws.Envelope{Type: agentws.TypeLogsLiveStart, LogsLiveStart: &agentws.LogsLiveStart{SinceDays: h.sinceDays()}}); err != nil {
			return err
		}
		h.liveConn = active
		return nil
	}
	var err error
	if h.UI != nil {
		err = h.UI.WithViewers(true, send)
	} else {
		err = send()
	}
	if active != nil && err == nil {
		h.liveStatus(active, true, "")
	} else if err != nil {
		h.liveStatus(nil, false, "agent_offline")
	}
	return err
}

// StopLive ignores stale OnEmpty callbacks after a new viewer has joined.
func (h *Hub) StopLive() error {
	var stoppedConn *websocket.Conn
	send := func() error {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.conn == nil || h.liveConn != h.conn {
			return nil
		}
		active := h.conn
		stoppedConn = active
		h.liveConn = nil
		return h.writeLiveLocked(active, agentws.Envelope{Type: agentws.TypeLogsLiveStop})
	}
	var err error
	if h.UI != nil {
		err = h.UI.WithViewers(false, send)
	} else {
		err = send()
	}
	if stoppedConn != nil {
		h.liveStatus(stoppedConn, false, "")
	}
	return err
}

// Caller holds h.mu, shared with all agent writes; a timeout closes the damaged
// websocket so a later Hello can resume catch-up with unchanged viewer demand.
func (h *Hub) writeLiveLocked(c *websocket.Conn, env agentws.Envelope) error {
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	_ = c.SetWriteDeadline(time.Now().Add(3 * time.Second))
	err = c.WriteMessage(websocket.TextMessage, raw)
	_ = c.SetWriteDeadline(time.Time{})
	if err != nil {
		_ = c.Close()
	}
	return err
}

func (h *Hub) ackLogs(c *websocket.Conn, id string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conn != c {
		return errOffline
	}
	return h.writeLiveLocked(c, agentws.Envelope{Type: agentws.TypeLogsAck, LogsAck: &agentws.LogsAck{ID: id}})
}

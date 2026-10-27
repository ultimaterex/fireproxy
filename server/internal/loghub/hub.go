package loghub

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"fireproxy/pkg/agentws"
	"fireproxy/server/internal/auth"

	"github.com/gorilla/websocket"
)

// Hub fans log lines out to browser Live viewers.
type Hub struct {
	// PublicOrigin is AUTH_PUBLIC_ORIGIN for WebSocket CheckOrigin.
	PublicOrigin string
	OnFirst      func() // first UI socket connected
	OnEmpty      func() // last UI socket closed

	mu         sync.Mutex
	conns      map[*websocket.Conn]struct{}
	lastStatus *agentws.LogsStatus
}

func (h *Hub) viewers() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.conns)
}

// ServeWS upgrades a browser Live session.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{
		CheckOrigin: auth.CheckOriginSameHost(h.PublicOrigin),
	}
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	h.mu.Lock()
	if h.conns == nil {
		h.conns = map[*websocket.Conn]struct{}{}
	}
	first := len(h.conns) == 0
	h.conns[c] = struct{}{}
	if !first && h.lastStatus != nil {
		raw, marshalErr := json.Marshal(agentws.Envelope{Type: agentws.TypeLogsStatus, LogsStatus: h.lastStatus})
		if marshalErr == nil {
			_ = c.SetWriteDeadline(time.Now().Add(2 * time.Second))
			if err := c.WriteMessage(websocket.TextMessage, raw); err != nil {
				delete(h.conns, c)
				h.mu.Unlock()
				_ = c.Close()
				return
			}
			_ = c.SetWriteDeadline(time.Time{})
		}
	}
	onFirst := h.OnFirst
	h.mu.Unlock()
	if first && onFirst != nil {
		onFirst()
	}

	defer func() {
		h.mu.Lock()
		_, present := h.conns[c]
		delete(h.conns, c)
		empty := present && len(h.conns) == 0
		if empty {
			h.lastStatus = nil
		}
		onEmpty := h.OnEmpty
		h.mu.Unlock()
		_ = c.Close()
		if empty && onEmpty != nil {
			onEmpty()
		}
	}()

	// Read until client disconnects (ignore payloads).
	for {
		if _, _, err := c.ReadMessage(); err != nil {
			return
		}
	}
}

// WithViewers serializes a subscriber-demand decision with membership changes.
// fn must not call a Hub method; live control takes locks in loghub->agenthub order.
func (h *Hub) WithViewers(want bool, fn func() error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if (len(h.conns) > 0) != want {
		return nil
	}
	return fn()
}

// BroadcastStatusIf checks current agent state while membership is stable. guard
// must not call a loghub method. All browser writes have bounded deadlines.
func (h *Hub) BroadcastStatusIf(st *agentws.LogsStatus, guard func() bool) {
	if st == nil {
		return
	}
	h.broadcast(agentws.Envelope{Type: agentws.TypeLogsStatus, LogsStatus: st}, guard)
}

// Broadcast sends a logs.batch envelope to all Live viewers.
func (h *Hub) Broadcast(batch *agentws.LogsBatch) {
	if batch == nil || len(batch.Lines) == 0 {
		return
	}
	h.broadcast(agentws.Envelope{Type: agentws.TypeLogsBatch, LogsBatch: batch}, nil)
}
func (h *Hub) BroadcastStatus(st *agentws.LogsStatus) { h.BroadcastStatusIf(st, nil) }
func (h *Hub) broadcast(env agentws.Envelope, guard func() bool) {
	raw, err := json.Marshal(env)
	if err != nil {
		return
	}
	h.mu.Lock()
	if guard != nil && !guard() {
		h.mu.Unlock()
		return
	}
	if len(h.conns) > 0 && env.Type == agentws.TypeLogsStatus && env.LogsStatus != nil {
		copy := *env.LogsStatus
		h.lastStatus = &copy
	}
	becameEmpty := false
	for c := range h.conns {
		_ = c.SetWriteDeadline(time.Now().Add(2 * time.Second))
		if c.WriteMessage(websocket.TextMessage, raw) != nil {
			delete(h.conns, c)
			_ = c.Close()
			becameEmpty = len(h.conns) == 0
		}
	}
	if becameEmpty {
		h.lastStatus = nil
	}
	onEmpty := h.OnEmpty
	h.mu.Unlock()
	if becameEmpty && onEmpty != nil {
		onEmpty()
	}
}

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
	conns      map[*websocket.Conn]*viewer
	lastStatus *agentws.LogsStatus
}

const (
	viewerQueueFrames   = 32
	viewerQueueBytes    = 16 * 1024 * 1024
	viewerClockInterval = 5 * time.Second
)

type viewer struct {
	conn        *websocket.Conn
	queue       chan []byte
	done        chan struct{}
	queuedBytes int // guarded by Hub.mu; excludes the single in-flight frame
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
		h.conns = map[*websocket.Conn]*viewer{}
	}
	first := len(h.conns) == 0
	v := &viewer{conn: c, queue: make(chan []byte, viewerQueueFrames), done: make(chan struct{})}
	h.conns[c] = v
	if !first && h.lastStatus != nil {
		raw, marshalErr := json.Marshal(agentws.Envelope{Type: agentws.TypeLogsStatus, LogsStatus: h.lastStatus})
		if marshalErr == nil {
			v.queue <- raw
			v.queuedBytes += len(raw)
		}
	}
	onFirst := h.OnFirst
	h.mu.Unlock()
	go h.writeViewer(v)
	if first && onFirst != nil {
		onFirst()
	}

	defer h.removeViewer(c)

	// Read until client disconnects (ignore payloads).
	for {
		if _, _, err := c.ReadMessage(); err != nil {
			return
		}
	}
}

// removeViewerLocked removes a subscriber once. Closing the socket unblocks
// its reader and writer; callbacks run only after releasing Hub.mu.
func (h *Hub) removeViewerLocked(c *websocket.Conn) func() {
	v, present := h.conns[c]
	if !present {
		return nil
	}
	delete(h.conns, c)
	close(v.done)
	_ = c.Close()
	if len(h.conns) != 0 {
		return nil
	}
	h.lastStatus = nil
	return h.OnEmpty
}

func (h *Hub) removeViewer(c *websocket.Conn) {
	h.mu.Lock()
	onEmpty := h.removeViewerLocked(c)
	h.mu.Unlock()
	if onEmpty != nil {
		onEmpty()
	}
}

func (h *Hub) writeViewer(v *viewer) {
	ticker := time.NewTicker(viewerClockInterval)
	defer ticker.Stop()
	write := func(raw []byte) bool {
		_ = v.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		err := v.conn.WriteMessage(websocket.TextMessage, raw)
		_ = v.conn.SetWriteDeadline(time.Time{})
		return err == nil
	}
	writeClock := func() bool {
		raw, err := json.Marshal(struct {
			Type       string `json:"type"`
			ServerTime int64  `json:"server_time"`
		}{Type: "logs.clock", ServerTime: time.Now().Unix()})
		return err == nil && write(raw)
	}
	for {
		select {
		case <-v.done:
			return
		case <-ticker.C:
			if !writeClock() {
				h.removeViewer(v.conn)
				return
			}
		case raw := <-v.queue:
			h.mu.Lock()
			v.queuedBytes -= len(raw)
			h.mu.Unlock()
			// Clock precedes every frame so the UI can evaluate even the first
			// live batch without assuming the browser's wall clock matches ours.
			if !writeClock() || !write(raw) {
				h.removeViewer(v.conn)
				return
			}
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
	var onEmpty func()
	for c, v := range h.conns {
		if len(raw) > viewerQueueBytes-v.queuedBytes {
			if cb := h.removeViewerLocked(c); cb != nil {
				onEmpty = cb
			}
			continue
		}
		select {
		case v.queue <- raw:
			v.queuedBytes += len(raw)
		default:
			if cb := h.removeViewerLocked(c); cb != nil {
				onEmpty = cb
			}
		}
	}
	h.mu.Unlock()
	if onEmpty != nil {
		onEmpty()
	}
}

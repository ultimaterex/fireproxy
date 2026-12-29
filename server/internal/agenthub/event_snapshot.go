package agenthub

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/eventread"
	"github.com/gorilla/websocket"
	"time"
)

var (
	ErrEventOffline     = errors.New("agent offline")
	ErrEventUnsupported = errors.New("agent snapshot capability unavailable")
	ErrEventBusy        = errors.New("agent snapshot busy")
	ErrEventTimeout     = errors.New("agent snapshot timeout")
)

type eventReply struct {
	result *agentws.EventResult
	err    error
}
type eventPending struct {
	id         string
	conn       *websocket.Conn
	generation uint64
	reply      chan eventReply
}

func (h *Hub) QueryEvents(ctx context.Context, q eventread.Query) (eventread.Snapshot, uint64, error) {
	q, err := q.Normalize(time.Now())
	if err != nil {
		return eventread.Snapshot{}, 0, err
	}
	h.mu.Lock()
	c, generation, capable, identityCapable, online, ready := h.conn, h.connectionGeneration, h.info.EventSnapshotV1, h.info.EventSourceIdentityV1, h.online, h.helloReady
	h.mu.Unlock()
	if c == nil || !online || !ready {
		return eventread.Snapshot{}, 0, ErrEventOffline
	}
	if !capable {
		return eventread.Snapshot{}, 0, ErrEventUnsupported
	}
	nonce := make([]byte, 16)
	if _, err = rand.Read(nonce); err != nil {
		return eventread.Snapshot{}, 0, ErrEventOffline
	}
	pending := &eventPending{id: hex.EncodeToString(nonce), conn: c, generation: generation, reply: make(chan eventReply, 1)}
	h.eventMu.Lock()
	if h.eventPending != nil {
		h.eventMu.Unlock()
		return eventread.Snapshot{}, 0, ErrEventBusy
	}
	h.eventPending = pending
	h.eventMu.Unlock()
	defer func() {
		h.eventMu.Lock()
		if h.eventPending == pending {
			h.eventPending = nil
		}
		h.eventMu.Unlock()
	}()
	frame, _ := json.Marshal(agentws.Envelope{Type: agentws.TypeEventRead, EventRead: &agentws.EventRead{ID: pending.id, Query: q}})
	if ctx.Err() != nil {
		return eventread.Snapshot{}, 0, ErrEventTimeout
	}
	h.mu.Lock()
	same := h.conn == c && h.connectionGeneration == generation
	if same {
		_ = c.SetWriteDeadline(time.Now().Add(3 * time.Second))
		err = c.WriteMessage(websocket.TextMessage, frame)
		_ = c.SetWriteDeadline(time.Time{})
	}
	h.mu.Unlock()
	if !same || err != nil {
		if err != nil {
			_ = c.Close()
		}
		return eventread.Snapshot{}, 0, ErrEventOffline
	}
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return eventread.Snapshot{}, 0, ErrEventTimeout
	case <-timer.C:
		return eventread.Snapshot{}, 0, ErrEventTimeout
	case reply := <-pending.reply:
		if reply.err != nil {
			return eventread.Snapshot{}, 0, reply.err
		}
		h.mu.Lock()
		same = h.conn == c && h.connectionGeneration == generation
		h.mu.Unlock()
		if !same {
			return eventread.Snapshot{}, 0, ErrEventOffline
		}
		result := reply.result
		if result == nil {
			return eventread.Snapshot{}, 0, eventread.ErrMalformed
		}
		switch result.Error {
		case "":
		case "busy":
			return eventread.Snapshot{}, 0, ErrEventBusy
		case "limit":
			return eventread.Snapshot{}, 0, eventread.ErrLimit
		case "unsupported":
			return eventread.Snapshot{}, 0, ErrEventUnsupported
		case "unavailable":
			return eventread.Snapshot{}, 0, eventread.ErrUnavailable
		default:
			return eventread.Snapshot{}, 0, eventread.ErrMalformed
		}
		if result.Snapshot == nil || result.Snapshot.Validate(q) != nil {
			return eventread.Snapshot{}, 0, eventread.ErrMalformed
		}
		if identityCapable && result.Snapshot.SourceIdentity == nil {
			return eventread.Snapshot{}, 0, eventread.ErrMalformed
		}
		if !identityCapable {
			result.Snapshot.SourceIdentity = nil
		}
		return *result.Snapshot, generation, nil
	}
}
func (h *Hub) acceptEvent(conn *websocket.Conn, result *agentws.EventResult) {
	h.eventMu.Lock()
	defer h.eventMu.Unlock()
	pending := h.eventPending
	if pending == nil || pending.conn != conn || pending.id != result.ID {
		return
	}
	select {
	case pending.reply <- eventReply{result: result}:
	default:
	}
}
func (h *Hub) failEvent(conn *websocket.Conn) {
	h.eventMu.Lock()
	defer h.eventMu.Unlock()
	pending := h.eventPending
	if pending == nil || pending.conn != conn {
		return
	}
	select {
	case pending.reply <- eventReply{err: ErrEventOffline}:
	default:
	}
}

package agenthub

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/flowread"
	"github.com/gorilla/websocket"
	"time"
)

var (
	ErrFlowOffline     = errors.New("agent offline")
	ErrFlowUnsupported = errors.New("agent snapshot capability unavailable")
	ErrFlowBusy        = errors.New("agent snapshot busy")
	ErrFlowTimeout     = errors.New("agent snapshot timeout")
)

type flowReply struct {
	result *agentws.FlowResult
	err    error
}
type flowPending struct {
	id         string
	conn       *websocket.Conn
	generation uint64
	reply      chan flowReply
}

func (h *Hub) ConnectionGeneration() uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.connectionGeneration
}
func (h *Hub) QueryFlows(ctx context.Context, q flowread.Query) (flowread.Snapshot, uint64, error) {
	q, err := q.Normalize(time.Now())
	if err != nil {
		return flowread.Snapshot{}, 0, err
	}
	h.mu.Lock()
	c, generation, capable, online, ready := h.conn, h.connectionGeneration, h.info.FlowSnapshotV1, h.online, h.helloReady
	h.mu.Unlock()
	if c == nil || !online || !ready {
		return flowread.Snapshot{}, 0, ErrFlowOffline
	}
	if !capable {
		return flowread.Snapshot{}, 0, ErrFlowUnsupported
	}
	nonce := make([]byte, 16)
	if _, err = rand.Read(nonce); err != nil {
		return flowread.Snapshot{}, 0, ErrFlowOffline
	}
	pending := &flowPending{id: hex.EncodeToString(nonce), conn: c, generation: generation, reply: make(chan flowReply, 1)}
	h.flowMu.Lock()
	if h.flowPending != nil {
		h.flowMu.Unlock()
		return flowread.Snapshot{}, 0, ErrFlowBusy
	}
	h.flowPending = pending
	h.flowMu.Unlock()
	defer func() {
		h.flowMu.Lock()
		if h.flowPending == pending {
			h.flowPending = nil
		}
		h.flowMu.Unlock()
	}()
	frame, _ := json.Marshal(agentws.Envelope{Type: agentws.TypeFlowRead, FlowRead: &agentws.FlowRead{ID: pending.id, Query: q}})
	if ctx.Err() != nil {
		return flowread.Snapshot{}, 0, ErrFlowTimeout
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
		return flowread.Snapshot{}, 0, ErrFlowOffline
	}
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return flowread.Snapshot{}, 0, ErrFlowTimeout
	case <-timer.C:
		return flowread.Snapshot{}, 0, ErrFlowTimeout
	case reply := <-pending.reply:
		if reply.err != nil {
			return flowread.Snapshot{}, 0, reply.err
		}
		h.mu.Lock()
		same = h.conn == c && h.connectionGeneration == generation
		h.mu.Unlock()
		if !same {
			return flowread.Snapshot{}, 0, ErrFlowOffline
		}
		result := reply.result
		if result == nil {
			return flowread.Snapshot{}, 0, flowread.ErrMalformed
		}
		switch result.Error {
		case "":
		case "busy":
			return flowread.Snapshot{}, 0, ErrFlowBusy
		case "limit":
			return flowread.Snapshot{}, 0, flowread.ErrLimit
		case "unsupported":
			return flowread.Snapshot{}, 0, ErrFlowUnsupported
		case "unavailable":
			return flowread.Snapshot{}, 0, flowread.ErrUnavailable
		default:
			return flowread.Snapshot{}, 0, flowread.ErrMalformed
		}
		if result.Snapshot == nil || result.Snapshot.Validate(q) != nil {
			return flowread.Snapshot{}, 0, flowread.ErrMalformed
		}
		return *result.Snapshot, generation, nil
	}
}
func (h *Hub) acceptFlow(conn *websocket.Conn, result *agentws.FlowResult) {
	h.flowMu.Lock()
	defer h.flowMu.Unlock()
	pending := h.flowPending
	if pending == nil || pending.conn != conn || pending.id != result.ID {
		return
	}
	select {
	case pending.reply <- flowReply{result: result}:
	default:
	}
}
func (h *Hub) failFlow(conn *websocket.Conn) {
	h.flowMu.Lock()
	defer h.flowMu.Unlock()
	pending := h.flowPending
	if pending == nil || pending.conn != conn {
		return
	}
	select {
	case pending.reply <- flowReply{err: ErrFlowOffline}:
	default:
	}
}

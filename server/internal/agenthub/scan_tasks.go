package agenthub

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/scantasks"
	"github.com/gorilla/websocket"
	"time"
)

var (
	ErrScanTasksOffline     = errors.New("agent offline")
	ErrScanTasksUnsupported = errors.New("agent stored scan task capability unavailable")
	ErrScanTasksBusy        = errors.New("agent stored scan task read busy")
	ErrScanTasksTimeout     = errors.New("agent stored scan task read timeout")
)

type scanTasksReply struct {
	result *agentws.ScanTasksResult
	err    error
}
type scanTasksPending struct {
	id         string
	conn       *websocket.Conn
	generation uint64
	reply      chan scanTasksReply
}

func (h *Hub) QueryScanTasks(ctx context.Context) (scantasks.Snapshot, uint64, error) {
	var err error
	h.mu.Lock()
	c, generation, capable, identityCapable, online, ready := h.conn, h.connectionGeneration, h.info.ScanTasksV1, h.info.ScanSourceIdentityV1, h.online, h.helloReady
	h.mu.Unlock()
	if c == nil || !online || !ready {
		return scantasks.Snapshot{}, 0, ErrScanTasksOffline
	}
	if !capable {
		return scantasks.Snapshot{}, 0, ErrScanTasksUnsupported
	}
	nonce := make([]byte, 16)
	if _, err = rand.Read(nonce); err != nil {
		return scantasks.Snapshot{}, 0, ErrScanTasksOffline
	}
	pending := &scanTasksPending{id: hex.EncodeToString(nonce), conn: c, generation: generation, reply: make(chan scanTasksReply, 1)}
	h.scanTasksMu.Lock()
	if h.scanTasksPending != nil {
		h.scanTasksMu.Unlock()
		return scantasks.Snapshot{}, 0, ErrScanTasksBusy
	}
	h.scanTasksPending = pending
	h.scanTasksMu.Unlock()
	defer func() {
		h.scanTasksMu.Lock()
		if h.scanTasksPending == pending {
			h.scanTasksPending = nil
		}
		h.scanTasksMu.Unlock()
	}()
	frame, _ := json.Marshal(agentws.Envelope{Type: agentws.TypeScanTasksRead, ScanTasksRead: &agentws.ScanTasksRead{ID: pending.id}})
	if ctx.Err() != nil {
		return scantasks.Snapshot{}, 0, ErrScanTasksTimeout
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
		return scantasks.Snapshot{}, 0, ErrScanTasksOffline
	}
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return scantasks.Snapshot{}, 0, ErrScanTasksTimeout
	case <-timer.C:
		return scantasks.Snapshot{}, 0, ErrScanTasksTimeout
	case reply := <-pending.reply:
		if reply.err != nil {
			return scantasks.Snapshot{}, 0, reply.err
		}
		h.mu.Lock()
		same = h.conn == c && h.connectionGeneration == generation
		h.mu.Unlock()
		if !same {
			return scantasks.Snapshot{}, 0, ErrScanTasksOffline
		}
		result := reply.result
		if result == nil {
			return scantasks.Snapshot{}, 0, scantasks.ErrMalformed
		}
		switch result.Error {
		case "":
		case "busy":
			return scantasks.Snapshot{}, 0, ErrScanTasksBusy
		case "limit":
			return scantasks.Snapshot{}, 0, scantasks.ErrMalformed
		case "unsupported":
			return scantasks.Snapshot{}, 0, ErrScanTasksUnsupported
		case "unavailable":
			return scantasks.Snapshot{}, 0, scantasks.ErrUnavailable
		default:
			return scantasks.Snapshot{}, 0, scantasks.ErrMalformed
		}
		if result.Snapshot == nil || result.Snapshot.Validate() != nil {
			return scantasks.Snapshot{}, 0, scantasks.ErrMalformed
		}
		if identityCapable && result.Snapshot.SourceIdentity == nil {
			return scantasks.Snapshot{}, 0, scantasks.ErrMalformed
		}
		if !identityCapable {
			result.Snapshot.SourceIdentity = nil
		}
		return *result.Snapshot, generation, nil
	}
}
func (h *Hub) acceptScanTasks(conn *websocket.Conn, result *agentws.ScanTasksResult) {
	h.scanTasksMu.Lock()
	defer h.scanTasksMu.Unlock()
	pending := h.scanTasksPending
	if pending == nil || pending.conn != conn || pending.id != result.ID {
		return
	}
	select {
	case pending.reply <- scanTasksReply{result: result}:
	default:
	}
}
func (h *Hub) failScanTasks(conn *websocket.Conn) {
	h.scanTasksMu.Lock()
	defer h.scanTasksMu.Unlock()
	pending := h.scanTasksPending
	if pending == nil || pending.conn != conn {
		return
	}
	select {
	case pending.reply <- scanTasksReply{err: ErrScanTasksOffline}:
	default:
	}
}

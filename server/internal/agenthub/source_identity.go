package agenthub

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/sourceidentity"
	"github.com/gorilla/websocket"
	"time"
)

var (
	ErrSourceIdentityOffline     = errors.New("agent offline")
	ErrSourceIdentityUnsupported = errors.New("agent source identity capability unavailable")
	ErrSourceIdentityBusy        = errors.New("agent source identity read busy")
	ErrSourceIdentityTimeout     = errors.New("agent source identity read timeout")
)

type sourceIdentityReply struct {
	result *agentws.SourceIdentityResult
	err    error
}
type sourceIdentityPending struct {
	id         string
	conn       *websocket.Conn
	generation uint64
	reply      chan sourceIdentityReply
}

func (h *Hub) QuerySourceIdentity(ctx context.Context) (sourceidentity.Snapshot, uint64, error) {
	var err error
	h.mu.Lock()
	c, generation, capable, online, ready := h.conn, h.connectionGeneration, h.info.SourceIdentityV1, h.online, h.helloReady
	h.mu.Unlock()
	if c == nil || !online || !ready {
		return sourceidentity.Snapshot{}, 0, ErrSourceIdentityOffline
	}
	if !capable {
		return sourceidentity.Snapshot{}, 0, ErrSourceIdentityUnsupported
	}
	nonce := make([]byte, 16)
	if _, err = rand.Read(nonce); err != nil {
		return sourceidentity.Snapshot{}, 0, ErrSourceIdentityOffline
	}
	pending := &sourceIdentityPending{id: hex.EncodeToString(nonce), conn: c, generation: generation, reply: make(chan sourceIdentityReply, 1)}
	h.sourceIdentityMu.Lock()
	if h.sourceIdentityPending != nil {
		h.sourceIdentityMu.Unlock()
		return sourceidentity.Snapshot{}, 0, ErrSourceIdentityBusy
	}
	h.sourceIdentityPending = pending
	h.sourceIdentityMu.Unlock()
	defer func() {
		h.sourceIdentityMu.Lock()
		if h.sourceIdentityPending == pending {
			h.sourceIdentityPending = nil
		}
		h.sourceIdentityMu.Unlock()
	}()
	frame, _ := json.Marshal(agentws.Envelope{Type: agentws.TypeSourceIdentityRead, SourceIdentityRead: &agentws.SourceIdentityRead{ID: pending.id}})
	if ctx.Err() != nil {
		return sourceidentity.Snapshot{}, 0, ErrSourceIdentityTimeout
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
		return sourceidentity.Snapshot{}, 0, ErrSourceIdentityOffline
	}
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return sourceidentity.Snapshot{}, 0, ErrSourceIdentityTimeout
	case <-timer.C:
		return sourceidentity.Snapshot{}, 0, ErrSourceIdentityTimeout
	case reply := <-pending.reply:
		if reply.err != nil {
			return sourceidentity.Snapshot{}, 0, reply.err
		}
		h.mu.Lock()
		same = h.conn == c && h.connectionGeneration == generation
		h.mu.Unlock()
		if !same {
			return sourceidentity.Snapshot{}, 0, ErrSourceIdentityOffline
		}
		result := reply.result
		if result == nil {
			return sourceidentity.Snapshot{}, 0, sourceidentity.ErrMalformed
		}
		switch result.Error {
		case "":
		case "busy":
			return sourceidentity.Snapshot{}, 0, ErrSourceIdentityBusy
		case "limit":
			return sourceidentity.Snapshot{}, 0, sourceidentity.ErrMalformed
		case "unsupported":
			return sourceidentity.Snapshot{}, 0, ErrSourceIdentityUnsupported
		case "unavailable":
			return sourceidentity.Snapshot{}, 0, sourceidentity.ErrUnavailable
		default:
			return sourceidentity.Snapshot{}, 0, sourceidentity.ErrMalformed
		}
		if result.Snapshot == nil || result.Snapshot.Validate() != nil {
			return sourceidentity.Snapshot{}, 0, sourceidentity.ErrMalformed
		}
		return *result.Snapshot, generation, nil
	}
}
func (h *Hub) acceptSourceIdentity(conn *websocket.Conn, result *agentws.SourceIdentityResult) {
	h.sourceIdentityMu.Lock()
	defer h.sourceIdentityMu.Unlock()
	pending := h.sourceIdentityPending
	if pending == nil || pending.conn != conn || pending.id != result.ID {
		return
	}
	select {
	case pending.reply <- sourceIdentityReply{result: result}:
	default:
	}
}
func (h *Hub) failSourceIdentity(conn *websocket.Conn) {
	h.sourceIdentityMu.Lock()
	defer h.sourceIdentityMu.Unlock()
	pending := h.sourceIdentityPending
	if pending == nil || pending.conn != conn {
		return
	}
	select {
	case pending.reply <- sourceIdentityReply{err: ErrSourceIdentityOffline}:
	default:
	}
}

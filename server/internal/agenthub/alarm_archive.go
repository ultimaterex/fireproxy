package agenthub

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/alarmarchive"
	"github.com/gorilla/websocket"
	"time"
)

var (
	ErrAlarmArchiveOffline     = errors.New("agent offline")
	ErrAlarmArchiveUnsupported = errors.New("agent archive membership capability unavailable")
	ErrAlarmArchiveBusy        = errors.New("agent archive membership read busy")
	ErrAlarmArchiveTimeout     = errors.New("agent archive membership read timeout")
)

type alarmArchiveReply struct {
	result *agentws.AlarmArchiveResult
	err    error
}
type alarmArchivePending struct {
	id         string
	conn       *websocket.Conn
	generation uint64
	reply      chan alarmArchiveReply
}

func (h *Hub) QueryAlarmArchive(ctx context.Context) (alarmarchive.Snapshot, uint64, error) {
	var err error
	h.mu.Lock()
	c, generation, capable, online, ready := h.conn, h.connectionGeneration, h.info.AlarmArchiveV1, h.online, h.helloReady
	h.mu.Unlock()
	if c == nil || !online || !ready {
		return alarmarchive.Snapshot{}, 0, ErrAlarmArchiveOffline
	}
	if !capable {
		return alarmarchive.Snapshot{}, 0, ErrAlarmArchiveUnsupported
	}
	nonce := make([]byte, 16)
	if _, err = rand.Read(nonce); err != nil {
		return alarmarchive.Snapshot{}, 0, ErrAlarmArchiveOffline
	}
	pending := &alarmArchivePending{id: hex.EncodeToString(nonce), conn: c, generation: generation, reply: make(chan alarmArchiveReply, 1)}
	h.alarmArchiveMu.Lock()
	if h.alarmArchivePending != nil {
		h.alarmArchiveMu.Unlock()
		return alarmarchive.Snapshot{}, 0, ErrAlarmArchiveBusy
	}
	h.alarmArchivePending = pending
	h.alarmArchiveMu.Unlock()
	defer func() {
		h.alarmArchiveMu.Lock()
		if h.alarmArchivePending == pending {
			h.alarmArchivePending = nil
		}
		h.alarmArchiveMu.Unlock()
	}()
	frame, _ := json.Marshal(agentws.Envelope{Type: agentws.TypeAlarmArchiveRead, AlarmArchiveRead: &agentws.AlarmArchiveRead{ID: pending.id}})
	if ctx.Err() != nil {
		return alarmarchive.Snapshot{}, 0, ErrAlarmArchiveTimeout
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
		return alarmarchive.Snapshot{}, 0, ErrAlarmArchiveOffline
	}
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return alarmarchive.Snapshot{}, 0, ErrAlarmArchiveTimeout
	case <-timer.C:
		return alarmarchive.Snapshot{}, 0, ErrAlarmArchiveTimeout
	case reply := <-pending.reply:
		if reply.err != nil {
			return alarmarchive.Snapshot{}, 0, reply.err
		}
		h.mu.Lock()
		same = h.conn == c && h.connectionGeneration == generation
		h.mu.Unlock()
		if !same {
			return alarmarchive.Snapshot{}, 0, ErrAlarmArchiveOffline
		}
		result := reply.result
		if result == nil {
			return alarmarchive.Snapshot{}, 0, alarmarchive.ErrMalformed
		}
		switch result.Error {
		case "":
		case "busy":
			return alarmarchive.Snapshot{}, 0, ErrAlarmArchiveBusy
		case "limit":
			return alarmarchive.Snapshot{}, 0, alarmarchive.ErrMalformed
		case "unsupported":
			return alarmarchive.Snapshot{}, 0, ErrAlarmArchiveUnsupported
		case "unavailable":
			return alarmarchive.Snapshot{}, 0, alarmarchive.ErrUnavailable
		default:
			return alarmarchive.Snapshot{}, 0, alarmarchive.ErrMalformed
		}
		if result.Snapshot == nil || result.Snapshot.Validate() != nil {
			return alarmarchive.Snapshot{}, 0, alarmarchive.ErrMalformed
		}
		if result.Snapshot.SourceIdentity == nil {
			return alarmarchive.Snapshot{}, 0, alarmarchive.ErrMalformed
		}
		return *result.Snapshot, generation, nil
	}
}
func (h *Hub) acceptAlarmArchive(conn *websocket.Conn, result *agentws.AlarmArchiveResult) {
	h.alarmArchiveMu.Lock()
	defer h.alarmArchiveMu.Unlock()
	pending := h.alarmArchivePending
	if pending == nil || pending.conn != conn || pending.id != result.ID {
		return
	}
	select {
	case pending.reply <- alarmArchiveReply{result: result}:
	default:
	}
}
func (h *Hub) failAlarmArchive(conn *websocket.Conn) {
	h.alarmArchiveMu.Lock()
	defer h.alarmArchiveMu.Unlock()
	pending := h.alarmArchivePending
	if pending == nil || pending.conn != conn {
		return
	}
	select {
	case pending.reply <- alarmArchiveReply{err: ErrAlarmArchiveOffline}:
	default:
	}
}

package wsclient

import (
	"context"
	"encoding/hex"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/alarmarchive"
	"github.com/gorilla/websocket"
	"time"
)

func (c *Client) readAlarmArchive(parent context.Context, conn *websocket.Conn, request agentws.AlarmArchiveRead) {
	c.mu.Lock()
	current := conn != nil && c.conn == conn
	c.mu.Unlock()
	if !current || len(request.ID) != 32 {
		return
	}
	if _, err := hex.DecodeString(request.ID); err != nil {
		return
	}
	result := agentws.AlarmArchiveResult{ID: request.ID}
	c.alarmArchiveMu.Lock()
	busy := c.alarmArchiveBusy
	if !busy {
		c.alarmArchiveBusy = true
	}
	c.alarmArchiveMu.Unlock()
	if busy {
		result.Error = "busy"
	} else {
		defer func() { c.alarmArchiveMu.Lock(); c.alarmArchiveBusy = false; c.alarmArchiveMu.Unlock() }()
		if c.ReadAlarmArchive == nil {
			result.Error = "unsupported"
		} else {
			ctx, cancel := context.WithTimeout(parent, 8*time.Second)
			snapshot, err := c.ReadAlarmArchive(ctx)
			ctxErr := ctx.Err()
			cancel()
			if ctxErr != nil {
				err = alarmarchive.ErrUnavailable
			}
			if err != nil {
				result.Error = alarmarchive.ErrorCode(err)
			} else if snapshot.Validate() != nil {
				result.Error = "malformed"
			} else {
				result.Snapshot = &snapshot
			}
		}
	}
	c.mu.Lock()
	same := c.conn == conn
	c.mu.Unlock()
	if same {
		if err := c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeAlarmArchiveResult, AlarmArchiveResult: &result}); err != nil {
			_ = conn.Close()
		}
	}
}

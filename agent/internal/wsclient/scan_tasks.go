package wsclient

import (
	"context"
	"encoding/hex"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/scantasks"
	"github.com/gorilla/websocket"
	"time"
)

func (c *Client) readScanTasks(parent context.Context, conn *websocket.Conn, request agentws.ScanTasksRead) {
	c.mu.Lock()
	current := conn != nil && c.conn == conn
	c.mu.Unlock()
	if !current || len(request.ID) != 32 {
		return
	}
	if _, err := hex.DecodeString(request.ID); err != nil {
		return
	}
	result := agentws.ScanTasksResult{ID: request.ID}
	c.scanTasksMu.Lock()
	busy := c.scanTasksBusy
	if !busy {
		c.scanTasksBusy = true
	}
	c.scanTasksMu.Unlock()
	if busy {
		result.Error = "busy"
	} else {
		defer func() { c.scanTasksMu.Lock(); c.scanTasksBusy = false; c.scanTasksMu.Unlock() }()
		if c.ReadScanTasks == nil {
			result.Error = "unsupported"
		} else {
			ctx, cancel := context.WithTimeout(parent, 8*time.Second)
			snapshot, err := c.ReadScanTasks(ctx)
			ctxErr := ctx.Err()
			cancel()
			if ctxErr != nil {
				err = scantasks.ErrUnavailable
			}
			if err != nil {
				result.Error = scantasks.ErrorCode(err)
			} else if snapshot.Validate() != nil {
				result.Error = "malformed"
			} else {
				snapshot.CapturedAt = time.Now().UnixMilli()
				result.Snapshot = &snapshot
			}
		}
	}
	c.mu.Lock()
	same := c.conn == conn
	c.mu.Unlock()
	if same {
		if err := c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeScanTasksResult, ScanTasksResult: &result}); err != nil {
			_ = conn.Close()
		}
	}
}

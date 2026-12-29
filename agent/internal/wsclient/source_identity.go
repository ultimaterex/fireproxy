package wsclient

import (
	"context"
	"encoding/hex"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/sourceidentity"
	"github.com/gorilla/websocket"
	"time"
)

func (c *Client) readSourceIdentity(parent context.Context, conn *websocket.Conn, request agentws.SourceIdentityRead) {
	c.mu.Lock()
	current := conn != nil && c.conn == conn
	c.mu.Unlock()
	if !current || len(request.ID) != 32 {
		return
	}
	if _, err := hex.DecodeString(request.ID); err != nil {
		return
	}
	result := agentws.SourceIdentityResult{ID: request.ID}
	c.sourceIdentityMu.Lock()
	busy := c.sourceIdentityBusy
	if !busy {
		c.sourceIdentityBusy = true
	}
	c.sourceIdentityMu.Unlock()
	if busy {
		result.Error = "busy"
	} else {
		defer func() { c.sourceIdentityMu.Lock(); c.sourceIdentityBusy = false; c.sourceIdentityMu.Unlock() }()
		if c.ReadSourceIdentity == nil {
			result.Error = "unsupported"
		} else {
			ctx, cancel := context.WithTimeout(parent, 8*time.Second)
			snapshot, err := c.ReadSourceIdentity(ctx)
			ctxErr := ctx.Err()
			cancel()
			if ctxErr != nil {
				err = sourceidentity.ErrUnavailable
			}
			if err != nil {
				result.Error = sourceidentity.ErrorCode(err)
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
		if err := c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeSourceIdentityResult, SourceIdentityResult: &result}); err != nil {
			_ = conn.Close()
		}
	}
}

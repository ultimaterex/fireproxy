package wsclient

import (
	"context"
	"encoding/hex"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/eventread"
	"github.com/gorilla/websocket"
	"time"
)

func (c *Client) readEvents(parent context.Context, conn *websocket.Conn, request agentws.EventRead) {
	c.mu.Lock()
	current := conn != nil && c.conn == conn
	c.mu.Unlock()
	if !current {
		return
	}
	if len(request.ID) != 32 {
		return
	}
	if _, err := hex.DecodeString(request.ID); err != nil {
		return
	}
	result := agentws.EventResult{ID: request.ID}
	normalized, err := request.Query.Normalize(time.Now())
	if err != nil {
		result.Error = "invalid"
		_ = c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeEventResult, EventResult: &result})
		return
	}
	request.Query = normalized
	c.eventMu.Lock()
	busy := c.eventBusy
	if !busy {
		c.eventBusy = true
	}
	c.eventMu.Unlock()
	if busy {
		result.Error = "busy"
	} else {
		defer func() { c.eventMu.Lock(); c.eventBusy = false; c.eventMu.Unlock() }()
		if c.ReadEvents == nil {
			result.Error = "unsupported"
		} else {
			ctx, cancel := context.WithTimeout(parent, 8*time.Second)
			snapshot, err := c.ReadEvents(ctx, request.Query)
			ctxErr := ctx.Err()
			cancel()
			if ctxErr != nil {
				err = eventread.ErrUnavailable
			}
			if err != nil {
				result.Error = eventread.ErrorCode(err)
			} else if snapshot.Validate(request.Query) != nil {
				result.Error = "incomplete"
			} else {
				result.Snapshot = &snapshot
			}
		}
	}
	// A request belongs to this exact connection; never reply on its replacement.
	c.mu.Lock()
	same := c.conn == conn
	c.mu.Unlock()
	if same {
		if err := c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeEventResult, EventResult: &result}); err != nil {
			_ = conn.Close()
		}
	}
}

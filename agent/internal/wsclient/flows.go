package wsclient

import (
	"context"
	"encoding/hex"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/flowread"
	"github.com/gorilla/websocket"
	"time"
)

func (c *Client) readFlows(parent context.Context, conn *websocket.Conn, request agentws.FlowRead) {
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
	result := agentws.FlowResult{ID: request.ID}
	normalized, err := request.Query.Normalize(time.Now())
	if err != nil {
		result.Error = "invalid"
		_ = c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeFlowResult, FlowResult: &result})
		return
	}
	request.Query = normalized
	c.flowMu.Lock()
	busy := c.flowBusy
	if !busy {
		c.flowBusy = true
	}
	c.flowMu.Unlock()
	if busy {
		result.Error = "busy"
	} else {
		defer func() { c.flowMu.Lock(); c.flowBusy = false; c.flowMu.Unlock() }()
		if c.ReadFlows == nil {
			result.Error = "unsupported"
		} else {
			ctx, cancel := context.WithTimeout(parent, 8*time.Second)
			snapshot, err := c.ReadFlows(ctx, request.Query)
			cancel()
			if err != nil {
				result.Error = flowread.ErrorCode(err)
			} else if snapshot.Validate(request.Query) != nil {
				result.Error = "incomplete"
			} else {
				snapshot.CapturedAt = time.Now().UnixMilli()
				result.Snapshot = &snapshot
			}
		}
	}
	// A request belongs to this exact connection; never reply on its replacement.
	c.mu.Lock()
	same := c.conn == conn
	c.mu.Unlock()
	if same {
		if err := c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeFlowResult, FlowResult: &result}); err != nil {
			_ = conn.Close()
		}
	}
}

package wsclient

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fireproxy/agent/internal/svclogs"
	"fireproxy/pkg/agentws"
	"fmt"
	"github.com/gorilla/websocket"
	"time"
)

// Transport delivery IDs are fresh for every attempt. Source EventIDs remain
// unchanged so a lost ACK can replay durable events without duplicating rows.
func (c *Client) sendBatch(conn *websocket.Conn, batch agentws.LogsBatch) error {
	return c.sendBatchContext(context.Background(), conn, batch)
}
func (c *Client) sendBatchContext(ctx context.Context, conn *websocket.Conn, batch agentws.LogsBatch) error {
	return c.sendLogBatchContext(ctx, conn, batch, 10*time.Second)
}
func (c *Client) sendLogBatch(conn *websocket.Conn, batch agentws.LogsBatch, timeout time.Duration) error {
	return c.sendLogBatchContext(context.Background(), conn, batch, timeout)
}
func (c *Client) sendLogBatchContext(ctx context.Context, conn *websocket.Conn, batch agentws.LogsBatch, timeout time.Duration) error {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("log delivery identity unavailable")
	}
	batch.ID = "log:" + hex.EncodeToString(nonce)
	ack := make(chan struct{}, 1)
	c.mu.Lock()
	if err := ctx.Err(); err != nil {
		c.mu.Unlock()
		return err
	}
	if conn == nil || c.conn != conn {
		c.mu.Unlock()
		return fmt.Errorf("log connection changed")
	}
	if c.acks == nil {
		c.acks = map[string]chan struct{}{}
	}
	if c.acks[batch.ID] != nil {
		c.mu.Unlock()
		return fmt.Errorf("log delivery identity collision")
	}
	c.acks[batch.ID] = ack
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if c.acks[batch.ID] == ack {
			delete(c.acks, batch.ID)
		}
		c.mu.Unlock()
	}()
	if err := c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeLogsBatch, LogsBatch: &batch}); err != nil {
		return err
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-ack:
	case <-timer.C:
		_ = conn.Close()
		return fmt.Errorf("log acknowledgement timeout")
	}
	c.mu.Lock()
	current := c.conn == conn
	c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if !current {
		return fmt.Errorf("log connection changed")
	}
	return nil
}
func (c *Client) acceptLogsAck(conn *websocket.Conn, id string) {
	if len(id) != 36 || id[:4] != "log:" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if conn == nil || c.conn != conn {
		return
	}
	if ack := c.acks[id]; ack != nil {
		select {
		case ack <- struct{}{}:
		default:
		}
	}
}
func (c *Client) applyLogCursors(conn *websocket.Conn, pending *svclogs.PendingCursors) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if conn == nil || c.conn != conn {
		return fmt.Errorf("log connection changed before cursor commit")
	}
	return c.Collector.ApplyCursors(pending)
}
func (c *Client) applyLiveACLCursor(conn *websocket.Conn, offset int64, identity string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if conn == nil || c.conn != conn {
		return fmt.Errorf("log connection changed before live cursor commit")
	}
	if c.Follow != nil && c.Follow.Store != nil {
		c.Follow.Store.ACLOffset = offset
		if identity != "" {
			c.Follow.Store.ACLIdentity = identity
		}
		return c.Follow.Store.Save()
	}
	return nil
}

// Separate ACK kind and namespace: an event ACK cannot release a log waiter.
func (c *Client) acceptAgentEventsAck(conn *websocket.Conn, id string) {
	if len(id) < 4 || id[:3] != "ae-" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if conn == nil || c.conn != conn {
		return
	}
	if ack := c.acks[id]; ack != nil {
		select {
		case ack <- struct{}{}:
		default:
		}
	}
}

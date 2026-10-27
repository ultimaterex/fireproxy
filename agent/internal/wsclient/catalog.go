package wsclient

import (
	"encoding/hex"
	"fireproxy/pkg/agentws"
	"github.com/gorilla/websocket"
)

func (c *Client) runCatalog(conn *websocket.Conn, request agentws.CatalogPush) {
	if request.RequestID != "" {
		if len(request.RequestID) != 32 {
			return
		}
		if _, err := hex.DecodeString(request.RequestID); err != nil {
			return
		}
	}
	c.mu.Lock()
	current := conn != nil && c.conn == conn
	c.mu.Unlock()
	if !current {
		return
	}
	status := &agentws.CatalogStatus{RequestID: request.RequestID}
	if c.OnCatalog == nil {
		status.Error = "catalog_error"
	} else if err := c.OnCatalog(); err != nil {
		status.Error = "catalog_error"
	}
	c.mu.Lock()
	current = c.conn == conn
	c.mu.Unlock()
	if !current {
		return
	}
	_ = c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeCatalogStatus, CatalogStatus: status})
}

package wsclient

import (
	"errors"
	"fireproxy/pkg/agentws"
	"strings"
	"testing"
	"time"
)

func TestCatalogEchoesNonceAndSanitizesCallbackFailure(t *testing.T) {
	for _, kind := range []string{"success", "error", "unavailable", "invalid", "replacement"} {
		t.Run(kind, func(t *testing.T) {
			c, conn, peer := clientFlowPair(t)
			calls := 0
			c.OnCatalog = func() error {
				calls++
				if kind == "replacement" {
					c.mu.Lock()
					c.conn = nil
					c.mu.Unlock()
				}
				if kind == "error" {
					return errors.New("SECRET")
				}
				return nil
			}
			if kind == "unavailable" {
				c.OnCatalog = nil
			}
			request := agentws.CatalogPush{RequestID: strings.Repeat("a", 32)}
			if kind == "invalid" {
				request.RequestID = "invalid"
			}
			c.runCatalog(conn, request)
			if kind == "invalid" {
				if calls != 0 {
					t.Fatal("invalid request invoked callback")
				}
				return
			}
			if kind == "replacement" {
				return
			}
			_ = peer.SetReadDeadline(time.Now().Add(time.Second))
			var env agentws.Envelope
			if err := peer.ReadJSON(&env); err != nil || env.CatalogStatus == nil || env.CatalogStatus.RequestID != request.RequestID {
				t.Fatalf("missing correlated response %v", err)
			}
			want := ""
			if kind != "success" {
				want = "catalog_error"
			}
			if env.CatalogStatus.Error != want {
				t.Fatal("callback error unsanitized")
			}
		})
	}
}

func TestCatalogStatusFrameRejectsOversizedPayloadBeforeWrite(t *testing.T) {
	c, conn, _ := clientFlowPair(t)
	err := c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeCatalogStatus, CatalogStatus: &agentws.CatalogStatus{Error: strings.Repeat("x", 4096)}})
	if err == nil {
		t.Fatal("oversized catalog frame accepted")
	}
}

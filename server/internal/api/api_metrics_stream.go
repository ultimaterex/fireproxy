package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// metricsStream reads the agent store only; it never starts a router operation.
func (s *Server) metricsStream(w http.ResponseWriter, r *http.Request) {
	flush, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	send := func(event string, data any) bool {
		raw, err := json.Marshal(data)
		if err != nil {
			return false
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw); err != nil {
			return false
		}
		flush.Flush()
		return true
	}
	defer http.NewResponseController(w).SetWriteDeadline(time.Time{})
	var last int64
	unavailable := false
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	for {
		found := false
		if s.Store != nil {
			if view, ok := s.Store.Latest(); ok {
				found = true
				if view.Snapshot.TS != last {
					last = view.Snapshot.TS
					if !send("message", map[string]any{"snapshot": view.Snapshot, "rates": view.Rates, "have_prev": view.HavePrev, "source": "agent"}) {
						return
					}
				}
			}
		}
		if !found && !unavailable {
			unavailable = true
			if !send("status", map[string]string{"state": "unavailable"}) {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		case <-heartbeat.C:
			if !send("status", map[string]string{"state": "connected"}) {
				return
			}
		}
	}
}

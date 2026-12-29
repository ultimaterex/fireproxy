package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"fireproxy/server/internal/fwapp"
	"fireproxy/server/internal/mspalarms"
)

func (s *Server) getFWAppMSPAlarms(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	query := r.URL.Query()
	for key, values := range query {
		if (key != "period" && key != "state") || len(values) != 1 {
			writeJSON(w, 400, map[string]any{"error": "invalid-msp-alarm-query"})
			return
		}
	}
	period, state := query.Get("period"), query.Get("state")
	if !mspalarms.ValidQuery(period, state) {
		writeJSON(w, 400, map[string]any{"error": "invalid-msp-alarm-query"})
		return
	}
	svc := s.fwApp()
	if svc == nil {
		writeJSON(w, 503, map[string]any{"error": "msp-not-configured"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	result, err := svc.GetMSPAlarms(ctx, period, state)
	if err == nil {
		writeJSON(w, 200, result)
		return
	}
	status, reason := 502, "msp-alarm-capture-unavailable"
	switch {
	case errors.Is(err, mspalarms.ErrUnconfigured):
		status, reason = 503, "msp-not-configured"
	case errors.Is(err, mspalarms.ErrInvalid):
		status, reason = 400, "invalid-msp-alarm-query"
	case errors.Is(err, fwapp.ErrNotPaired):
		status, reason = 409, "pairing-changed"
	}
	body := map[string]any{"error": reason}
	// Partial acquisition is useful evidence only when the full typed invariants
	// hold and its incompleteness is explicit. Never return raw provider errors.
	if errors.Is(err, mspalarms.ErrUnavailable) && result.Validate(period, state) == nil && !result.TraversalComplete && result.FailureReason != "" {
		body["result"] = result
	}
	writeJSON(w, status, body)
}

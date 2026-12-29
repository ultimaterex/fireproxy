package api

import (
	"encoding/json"
	"errors"
	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
	"io"
	"net/http"
)

func (s *Server) getFWAppQueueConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetQueueConfig(r.Context())
	if err != nil {
		http.Error(w, "queue configuration unavailable", 502)
		return
	}
	writeJSON(w, 200, view)
}
func (s *Server) patchFWAppQueueConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	var patch fwapp.QueueConfigPatch
	decoder := json.NewDecoder(io.LimitReader(r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&patch) != nil {
		http.Error(w, "invalid queue changes", 400)
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		http.Error(w, "invalid queue changes", 400)
		return
	}
	result, err := svc.UpdateQueueConfig(r.Context(), patch)
	if result.Before != nil && (result.Changed || errors.Is(err, fwapp.ErrQueueUncertain)) {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionQueueConfig, Target: "global", Summary: "Update Smart Queue configuration", ActorKind: kind, Actor: actor, Before: fwapp.QueueConfigHistory(result.Before, patch), Err: err}
		if result.Changed {
			outcome.After = fwapp.QueueConfigHistory(result.View.Queue, patch)
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrQueueConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		if errors.Is(err, fwapp.ErrQueueInvalid) {
			code = 400
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, result)
}

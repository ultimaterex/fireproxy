package api

import (
	"encoding/json"
	"errors"
	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
	"io"
	"net/http"
)

func (s *Server) getFWAppQueueRuleConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	view, err := svc.GetQueueRuleConfig(r.Context(), r.PathValue("id"))
	if err != nil {
		http.Error(w, "queue rule configuration unavailable", http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
func (s *Server) patchFWAppQueueRuleConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	var patch fwapp.QueueRuleConfigPatch
	dec := json.NewDecoder(io.LimitReader(r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&patch) != nil {
		http.Error(w, "invalid queue rule changes", http.StatusBadRequest)
		return
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		http.Error(w, "invalid queue rule changes", http.StatusBadRequest)
		return
	}
	result, err := svc.UpdateQueueRuleConfig(r.Context(), r.PathValue("id"), patch)
	if result.Before != nil && (result.Changed || errors.Is(err, fwapp.ErrQueueRuleUncertain)) {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionQueueRuleConfig, Target: r.PathValue("id"), Summary: "Update queue rule configuration", ActorKind: kind, Actor: actor, Before: fwapp.QueueRuleConfigHistory(*result.Before, patch), Err: err}
		if result.Changed {
			outcome.After = fwapp.QueueRuleConfigHistory(result.View, patch)
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, fwapp.ErrQueueRuleConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = http.StatusConflict
		}
		if errors.Is(err, fwapp.ErrQueueRuleReadOnly) {
			code = http.StatusConflict
		}
		if errors.Is(err, fwapp.ErrQueueRuleInvalid) {
			code = http.StatusBadRequest
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

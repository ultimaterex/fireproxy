package api

import (
	"encoding/json"
	"errors"
	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
	"io"
	"net/http"
)

func (s *Server) getFWAppSafeSearchConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	view, err := svc.GetSafeSearchConfig(r.Context())
	if err != nil {
		http.Error(w, "Safe Search configuration unavailable", http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
func (s *Server) patchFWAppSafeSearchConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	var patch fwapp.SafeSearchConfigPatch
	dec := json.NewDecoder(io.LimitReader(r.Body, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&patch) != nil {
		http.Error(w, "invalid Safe Search changes", http.StatusBadRequest)
		return
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		http.Error(w, "invalid Safe Search changes", http.StatusBadRequest)
		return
	}
	result, err := svc.UpdateSafeSearchConfig(r.Context(), patch)
	if result.Before != nil && (result.Changed || errors.Is(err, fwapp.ErrSafeSearchUncertain)) {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionSafeSearchConfig, Target: "global", Summary: "Update Safe Search platform preferences", ActorKind: kind, Actor: actor, Before: fwapp.SafeSearchConfigHistory(*result.Before, patch), Err: err}
		if result.Changed {
			outcome.After = fwapp.SafeSearchConfigHistory(result.View, patch)
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, fwapp.ErrSafeSearchConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = http.StatusConflict
		}
		if errors.Is(err, fwapp.ErrSafeSearchInvalid) {
			code = http.StatusBadRequest
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

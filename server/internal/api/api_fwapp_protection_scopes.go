package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
)

func (s *Server) getFWAppProtectionScopes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	view, err := svc.GetProtectionScopes(r.Context(), r.URL.Query().Get("service"))
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, fwapp.ErrProtectionScopeInvalid) {
			code = http.StatusBadRequest
		}
		http.Error(w, "protection scope policies unavailable", code)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
func (s *Server) patchFWAppProtectionScope(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	var patch fwapp.ProtectionScopePatch
	decoder := json.NewDecoder(io.LimitReader(r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&patch) != nil {
		http.Error(w, "invalid protection scope changes", http.StatusBadRequest)
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		http.Error(w, "invalid protection scope changes", http.StatusBadRequest)
		return
	}
	result, err := svc.UpdateProtectionScope(r.Context(), patch)
	if result.Before != nil && (result.Changed || errors.Is(err, fwapp.ErrProtectionScopeUncertain)) {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionProtectionScope, Target: patch.Kind + ":" + patch.ID, Summary: "Update " + patch.Service + " scope override", ActorKind: kind, Actor: actor, Before: map[string]any{"state": result.Before.State}, Err: err}
		if result.Changed {
			outcome.After = map[string]any{"state": result.Scope.State}
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, fwapp.ErrProtectionScopeInvalid) {
			code = http.StatusBadRequest
		}
		if errors.Is(err, fwapp.ErrProtectionScopeConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = http.StatusConflict
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

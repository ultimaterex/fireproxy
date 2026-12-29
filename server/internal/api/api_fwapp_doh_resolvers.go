package api

import (
	"encoding/json"
	"errors"
	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
	"io"
	"net/http"
)

func (s *Server) getFWAppDoHResolvers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	view, err := svc.GetDoHResolvers(r.Context())
	if err != nil {
		http.Error(w, "resolver configuration unavailable", http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) patchFWAppDoHResolvers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	var patch fwapp.DoHResolverPatch
	dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(&patch) != nil || !fwapp.ValidDoHRevision(patch.Revision) {
		http.Error(w, "invalid resolver changes", http.StatusBadRequest)
		return
	}
	var trailing any
	if dec.Decode(&trailing) != io.EOF {
		http.Error(w, "invalid resolver changes", http.StatusBadRequest)
		return
	}
	result, err := svc.UpdateDoHResolvers(r.Context(), patch)
	if result.Before != nil && (result.Changed || errors.Is(err, fwapp.ErrDoHResolverUncertain)) {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionDoHResolvers, Target: "global", Summary: "Update resolver selection", ActorKind: kind, Actor: actor, Before: fwapp.DoHResolverHistory(*result.Before), Err: err}
		if result.Changed {
			outcome.After = fwapp.DoHResolverHistory(result.View)
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, fwapp.ErrDoHResolverConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = http.StatusConflict
		}
		if errors.Is(err, fwapp.ErrDoHResolverInvalid) || errors.Is(err, fwapp.ErrDoHResolverEmpty) {
			code = http.StatusBadRequest
		}
		// Service errors are fixed safe strings; transport messages are never returned.
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

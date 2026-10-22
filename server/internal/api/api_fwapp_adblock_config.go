package api

import (
	"encoding/json"
	"errors"
	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
	"io"
	"net/http"
)

func (s *Server) getFWAppAdBlockConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetAdBlockConfig(r.Context())
	if err != nil {
		http.Error(w, "ad block configuration unavailable", 502)
		return
	}
	writeJSON(w, 200, view)
}
func (s *Server) patchFWAppAdBlockConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	var patch fwapp.AdBlockConfigPatch
	decoder := json.NewDecoder(io.LimitReader(r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&patch) != nil {
		http.Error(w, "invalid ad block changes", 400)
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		http.Error(w, "invalid ad block changes", 400)
		return
	}
	result, err := svc.UpdateAdBlockConfig(r.Context(), patch)
	if result.Before != nil && (result.Changed || errors.Is(err, fwapp.ErrAdBlockUncertain)) {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionAdBlockConfig, Target: "global", Summary: "Update configured Ad Block filter mode", ActorKind: kind, Actor: actor, Before: fwapp.AdBlockConfigHistory(*result.Before), Err: err}
		if result.Changed {
			outcome.After = fwapp.AdBlockConfigHistory(result.View)
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrAdBlockConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		if errors.Is(err, fwapp.ErrAdBlockInvalid) {
			code = 400
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, result)
}

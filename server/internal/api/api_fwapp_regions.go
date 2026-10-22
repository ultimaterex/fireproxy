package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
)

func (s *Server) getFWAppRegions(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetRegions(r.Context())
	if err != nil {
		http.Error(w, "region rules unavailable", 502)
		return
	}
	writeJSON(w, 200, view)
}
func (s *Server) postFWAppRegion(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	var request fwapp.CreateRegionRequest
	decoder := json.NewDecoder(io.LimitReader(r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil {
		http.Error(w, "invalid region rule", 400)
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		http.Error(w, "invalid region rule", 400)
		return
	}
	result, err := svc.CreateRegionRule(r.Context(), request)
	if result.Attempted {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionRegionRule, Target: request.Kind + ":" + request.ID, Summary: "Add region block " + request.Country, ActorKind: kind, Actor: actor, Err: err}
		if result.Rule != nil {
			outcome.After = map[string]any{"id": result.Rule.Rule.ID, "country": request.Country, "direction": request.Direction}
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrRegionInvalid) {
			code = 400
		}
		if errors.Is(err, fwapp.ErrRegionConflict) || errors.Is(err, fwapp.ErrRegionExists) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, result)
}

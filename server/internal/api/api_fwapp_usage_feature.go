package api

import (
	"encoding/json"
	"errors"
	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
	"io"
	"net/http"
)

func (s *Server) getFWAppUsageFeature(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetUsageFeature(r.Context())
	if err != nil {
		http.Error(w, "plan feature unavailable", 502)
		return
	}
	writeJSON(w, 200, view)
}
func (s *Server) patchFWAppUsageFeature(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	var patch fwapp.UsageFeaturePatch
	dec := json.NewDecoder(io.LimitReader(r.Body, 2048))
	dec.DisallowUnknownFields()
	if dec.Decode(&patch) != nil {
		http.Error(w, "invalid plan feature change", 400)
		return
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		http.Error(w, "invalid plan feature change", 400)
		return
	}
	result, err := svc.UpdateUsageFeature(r.Context(), patch)
	if result.Attempted {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionUsageFeature, Target: "global", Summary: "Update global plan feature", ActorKind: kind, Actor: actor, Err: err}
		if result.Before != nil {
			outcome.Before = map[string]any{"enabled": result.Before.Enabled, "override": result.Before.Override}
		}
		if result.Changed {
			outcome.After = map[string]any{"enabled": result.View.Enabled, "override": result.View.Override}
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrUsageFeatureInvalid) {
			code = 400
		}
		if errors.Is(err, fwapp.ErrUsageFeatureConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, result)
}

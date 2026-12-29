package api

import (
	"encoding/json"
	"errors"
	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
	"io"
	"net/http"
)

func (s *Server) getFWAppDDNSConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetDDNSConfig(r.Context())
	if err != nil {
		http.Error(w, "DDNS policy unavailable", 502)
		return
	}
	writeJSON(w, 200, view)
}
func (s *Server) patchFWAppDDNSConfig(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	var patch fwapp.DDNSConfigPatch
	decoder := json.NewDecoder(io.LimitReader(r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&patch) != nil {
		http.Error(w, "invalid DDNS policy changes", 400)
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		http.Error(w, "invalid DDNS policy changes", 400)
		return
	}
	result, err := svc.UpdateDDNSConfig(r.Context(), patch)
	if result.Before != nil && (result.Changed || errors.Is(err, fwapp.ErrDDNSConfigUncertain)) {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionDDNSConfig, Target: "global", Summary: "Update DDNS publication policy", ActorKind: kind, Actor: actor, Before: fwapp.DDNSConfigHistory(*result.Before, patch), Err: err}
		if result.Changed {
			outcome.After = fwapp.DDNSConfigHistory(result.View, patch)
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrDDNSConfigConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		if errors.Is(err, fwapp.ErrDDNSConfigInvalid) {
			code = 400
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, result)
}

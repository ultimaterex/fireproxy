package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
)

func (s *Server) getFWAppScanScope(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "invalid scan selection query", 400)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetScanScope(r.Context())
	if err != nil {
		http.Error(w, "scan selection observations unavailable", 502)
		return
	}
	writeJSON(w, 200, view)
}
func (s *Server) patchFWAppScanScope(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "invalid scan selection query", 400)
		return
	}
	var patch fwapp.ScanScopePatch
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&patch) != nil {
		http.Error(w, "invalid scan selection", 400)
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		http.Error(w, "invalid scan selection", 400)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	result, err := svc.UpdateScanScope(r.Context(), patch)
	if result.Attempted {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: "protection.scan_scope", Target: "existing_global_selection", Summary: "Change stored global internal scan selection", ActorKind: kind, Actor: actor, Err: err}
		if result.Before != nil {
			outcome.Before = fwapp.ScanScopeHistory(*result.Before)
		}
		if result.Changed && result.View != nil {
			outcome.After = fwapp.ScanScopeHistory(*result.View)
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrScanScopeInvalid) {
			code = 400
		}
		if errors.Is(err, fwapp.ErrScanScopeConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		writeJSON(w, code, map[string]any{"error": err.Error(), "result": result})
		return
	}
	writeJSON(w, 200, result)
}

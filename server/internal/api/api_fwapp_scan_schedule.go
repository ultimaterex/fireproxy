package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
)

func (s *Server) getFWAppScanSchedule(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "invalid scan schedule query", 400)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetScanSchedule(r.Context())
	if err != nil {
		http.Error(w, "scan schedule observations unavailable", 502)
		return
	}
	writeJSON(w, 200, view)
}
func (s *Server) patchFWAppScanSchedule(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "invalid scan schedule query", 400)
		return
	}
	var patch fwapp.ScanSchedulePatch
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&patch) != nil {
		http.Error(w, "invalid weekly scan schedule", 400)
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		http.Error(w, "invalid weekly scan schedule", 400)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	result, err := svc.UpdateScanSchedule(r.Context(), patch)
	if result.Attempted {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: "protection.scan_schedule", Target: "existing_global_schedule", Summary: "Change stored weekly internal scan schedule", ActorKind: kind, Actor: actor, Err: err}
		if result.Before != nil {
			outcome.Before = fwapp.ScanScheduleHistory(*result.Before)
		}
		if result.Changed && result.View != nil {
			outcome.After = fwapp.ScanScheduleHistory(*result.View)
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrScanScheduleInvalid) {
			code = 400
		}
		if errors.Is(err, fwapp.ErrScanScheduleConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		writeJSON(w, code, map[string]any{"error": err.Error(), "result": result})
		return
	}
	writeJSON(w, 200, result)
}

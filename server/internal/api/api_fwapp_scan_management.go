package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
)

func (s *Server) getFWAppScanManagement(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "invalid scan review query", 400)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetScanManagement(r.Context())
	if err != nil {
		http.Error(w, "scan management observations unavailable", 502)
		return
	}
	writeJSON(w, 200, view)
}

func (s *Server) postFWAppScanManagement(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "invalid scan request query", 400)
		return
	}
	var request fwapp.ScanManagementRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil {
		http.Error(w, "invalid scan request", 400)
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		http.Error(w, "invalid scan request", 400)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	result, err := svc.ManageScan(r.Context(), request)
	if result.Attempted {
		kind, actor := s.controlActor(r)
		s.controlHist().Record(controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: "protection.scan_" + request.Action, Target: result.Scope, Summary: "Internal scan " + request.Action + " request", ActorKind: kind, Actor: actor, Err: err, After: map[string]any{"outcome": result.Outcome}})
	}
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrScanManagementInvalid) {
			code = 400
		}
		if errors.Is(err, fwapp.ErrScanManagementConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		writeJSON(w, code, map[string]any{"error": err.Error(), "result": result})
		return
	}
	writeJSON(w, 200, result)
}

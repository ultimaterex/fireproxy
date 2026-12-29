package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
)

func (s *Server) getFWAppScanPolicyControls(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "invalid scan policy query", http.StatusBadRequest)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	view, err := svc.GetScanPolicyControls(r.Context())
	if err != nil {
		http.Error(w, "scan policy observations unavailable", http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func decodeScanPolicyPatch(w http.ResponseWriter, r *http.Request, target any) bool {
	if len(r.URL.Query()) != 0 {
		http.Error(w, "invalid scan policy query", http.StatusBadRequest)
		return false
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(target) != nil {
		http.Error(w, "invalid scan policy selection", http.StatusBadRequest)
		return false
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		http.Error(w, "invalid scan policy selection", http.StatusBadRequest)
		return false
	}
	return true
}

func (s *Server) patchFWAppScanTargetOverride(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var patch fwapp.ScanTargetOverridePatch
	if !decodeScanPolicyPatch(w, r, &patch) {
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	result, err := svc.UpdateScanTargetOverride(r.Context(), patch)
	var before map[string]any
	if result.Before != nil {
		for _, scope := range result.Before.Scopes {
			if scope.Kind == patch.Kind && scope.ID == patch.ID {
				before = map[string]any{"state": scope.State}
				break
			}
		}
	}
	var after map[string]any
	if result.Changed {
		after = map[string]any{"state": patch.State}
	}
	s.writeScanPolicyResult(w, r, result, err, "protection.scan_override", patch.Kind+":"+patch.ID, "Change stored scan selection override", before, after)
}

func (s *Server) patchFWAppScanRuntime(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var patch fwapp.ScanRuntimePatch
	if !decodeScanPolicyPatch(w, r, &patch) {
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	result, err := svc.UpdateScanRuntime(r.Context(), patch)
	var before, after map[string]any
	if result.Before != nil {
		before = map[string]any{"runtime_override": result.Before.RuntimeOverride, "reported_runtime": result.Before.Context.RuntimeEnabled}
	}
	if result.Changed && result.View != nil {
		after = map[string]any{"runtime_override": result.View.RuntimeOverride, "reported_runtime": result.View.Context.RuntimeEnabled}
	}
	s.writeScanPolicyResult(w, r, result, err, "protection.scan_runtime", "weak_password_scan", "Change reported scan runtime feature", before, after)
}

func (s *Server) writeScanPolicyResult(w http.ResponseWriter, r *http.Request, result fwapp.ScanPolicyControlsUpdate, err error, action, target, summary string, before, after map[string]any) {
	if result.Attempted {
		kind, actor := s.controlActor(r)
		s.controlHist().Record(controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: action, Target: target, Summary: summary, ActorKind: kind, Actor: actor, Before: before, After: after, Err: err})
	}
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, fwapp.ErrScanControlsInvalid) {
			code = http.StatusBadRequest
		}
		if errors.Is(err, fwapp.ErrScanControlsConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = http.StatusConflict
		}
		writeJSON(w, code, map[string]any{"error": err.Error(), "result": result})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

package api

import (
	"encoding/json"
	"errors"
	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
	"io"
	"net/http"
)

func (s *Server) getFWAppDNSRecords(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetDNSRecords(r.Context())
	if err != nil {
		http.Error(w, "custom DNS records unavailable", 502)
		return
	}
	writeJSON(w, 200, view)
}
func (s *Server) patchFWAppDNSRecords(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	var patch fwapp.DNSRecordsPatch
	decoder := json.NewDecoder(io.LimitReader(r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&patch) != nil {
		http.Error(w, "invalid DNS record changes", 400)
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		http.Error(w, "invalid DNS record changes", 400)
		return
	}
	result, err := svc.UpdateDNSRecords(r.Context(), patch)
	if result.Before != nil && (result.Changed || errors.Is(err, fwapp.ErrDNSRecordsUncertain)) {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionDNSRecords, Target: patch.ID, Summary: "Update custom DNS record", ActorKind: kind, Actor: actor, Before: fwapp.DNSRecordsHistory(*result.Before, patch), Err: err}
		if result.Changed {
			outcome.After = fwapp.DNSRecordsHistory(result.Record, patch)
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrDNSRecordsConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		if errors.Is(err, fwapp.ErrDNSRecordsInvalid) {
			code = 400
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, result)
}

func (s *Server) deleteFWAppDNSRecord(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	var request struct {
		Revision string `json:"revision"`
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil {
		http.Error(w, "invalid DNS removal", 400)
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		http.Error(w, "invalid DNS removal", 400)
		return
	}
	result, err := svc.DeleteDNSRecord(r.Context(), r.PathValue("id"), request.Revision)
	if result.Attempted && result.Before != nil {
		kind, actor := s.controlActor(r)
		s.controlHist().Record(controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionDNSRecordDelete, Target: r.PathValue("id"), Summary: "Remove custom DNS address mapping", ActorKind: kind, Actor: actor, Before: map[string]any{"domain": result.Before.Domain, "answer": result.Before.Answer, "scopes": result.Before.Scopes}, After: map[string]any{"deleted": result.Deleted}, Err: err})
	}
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrDNSRecordsInvalid) {
			code = 400
		}
		if errors.Is(err, fwapp.ErrDNSRecordsConflict) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, result)
}

package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
)

func (s *Server) getFWAppDNSCreation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetDNSCreation(r.Context())
	if err != nil {
		http.Error(w, "DNS records unavailable", 502)
		return
	}
	writeJSON(w, 200, view)
}
func (s *Server) postFWAppDNSCreate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	var request fwapp.DNSCreateRequest
	decoder := json.NewDecoder(io.LimitReader(r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil {
		http.Error(w, "invalid DNS record", 400)
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		http.Error(w, "invalid DNS record", 400)
		return
	}
	result, err := svc.CreateDNSRecord(r.Context(), request)
	if result.Attempted {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionDNSRecordCreate, Target: request.Kind + ":" + request.ID, Summary: "Create DNS record " + request.Domain, ActorKind: kind, Actor: actor, Err: err}
		if result.Record != nil {
			outcome.After = map[string]any{"id": result.Record.ID, "target": request.Domain, "answer": request.Answer, "action": result.Record.Action}
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrDNSCreateInvalid) {
			code = 400
		}
		if errors.Is(err, fwapp.ErrDNSCreateConflict) || errors.Is(err, fwapp.ErrDNSCreateExists) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, result)
}

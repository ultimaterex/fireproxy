package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
)

func (s *Server) getFWAppQueueCreation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	match := r.URL.Query().Get("match")
	if match != "" && match != "country" {
		http.Error(w, "invalid queue match", 400)
		return
	}
	read := svc.GetQueueCreation
	if match == "country" {
		read = svc.GetQueueCountryCreation
	}
	view, err := read(r.Context())
	if err != nil {
		http.Error(w, "queue rules unavailable", 502)
		return
	}
	writeJSON(w, 200, view)
}
func (s *Server) postFWAppQueueCreate(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	var request fwapp.QueueCreateRequest
	decoder := json.NewDecoder(io.LimitReader(r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil {
		http.Error(w, "invalid queue rule", 400)
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		http.Error(w, "invalid queue rule", 400)
		return
	}
	result, err := svc.CreateQueueRule(r.Context(), request)
	if result.Attempted {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionQueueRuleCreate, Target: request.Kind + ":" + request.ID, Summary: "Create queue rule " + request.Target, ActorKind: kind, Actor: actor, Err: err}
		if result.Rule != nil {
			outcome.After = map[string]any{"id": result.Rule.Rule.ID, "target": request.Target, "traffic_direction": request.TrafficDirection}
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrQueueCreateInvalid) {
			code = 400
		}
		if errors.Is(err, fwapp.ErrQueueCreateConflict) || errors.Is(err, fwapp.ErrQueueCreateExists) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, result)
}

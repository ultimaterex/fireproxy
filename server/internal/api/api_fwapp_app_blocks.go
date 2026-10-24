package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"fireproxy/server/internal/controlhist"
	"fireproxy/server/internal/fwapp"
)

func (s *Server) getFWAppAppBlocks(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetAppBlockCreation(r.Context())
	if err != nil {
		http.Error(w, "app block inventory unavailable", 502)
		return
	}
	writeJSON(w, 200, view)
}
func (s *Server) postFWAppAppBlock(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	var request fwapp.AppBlockCreateRequest
	decoder := json.NewDecoder(io.LimitReader(r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil {
		http.Error(w, "invalid app block", 400)
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		http.Error(w, "invalid app block", 400)
		return
	}
	result, err := svc.CreateAppBlock(r.Context(), request)
	if result.Attempted {
		kind, actor := s.controlActor(r)
		outcome := controlhist.Outcome{Scheme: controlhist.SchemeFirewalla, Action: controlhist.ActionAppBlockCreate, Target: request.Kind + ":" + request.ID, Summary: "Add app block " + request.App, ActorKind: kind, Actor: actor, Err: err}
		if result.Rule != nil {
			outcome.After = map[string]any{"id": result.Rule.Rule.ID, "app": request.App, "direction": request.Direction}
		}
		s.controlHist().Record(outcome)
	}
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrAppBlockInvalid) {
			code = 400
		}
		if errors.Is(err, fwapp.ErrAppBlockConflict) || errors.Is(err, fwapp.ErrAppBlockExists) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, result)
}

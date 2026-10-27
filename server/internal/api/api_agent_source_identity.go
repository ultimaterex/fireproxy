package api

import (
	"context"
	"fireproxy/server/internal/agenthub"
	"fireproxy/server/internal/fwapp"
	"net/http"
	"time"
)

type SourceIdentitySource interface {
	fwapp.AgentSourceIdentityReader
	Info() agenthub.AgentInfo
}

func (s *Server) sourceIdentitySource() SourceIdentitySource {
	if s.SourceIdentitySource != nil {
		return s.SourceIdentitySource
	}
	if s.AgentHub != nil {
		return s.AgentHub
	}
	return nil
}
func (s *Server) getAgentSourceIdentity(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "source identity comparison accepts no query parameters", 400)
		return
	}
	source := s.sourceIdentitySource()
	if source == nil {
		writeJSON(w, 200, fwapp.UnknownSourceIdentity("agent-unavailable"))
		return
	}
	info := source.Info()
	if !info.Online {
		writeJSON(w, 200, fwapp.UnknownSourceIdentity("agent-offline"))
		return
	}
	if !info.SourceIdentityV1 {
		writeJSON(w, 200, fwapp.UnknownSourceIdentity("agent-upgrade-required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	writeJSON(w, 200, s.fwApp().CompareAgentSourceIdentity(ctx, source))
}

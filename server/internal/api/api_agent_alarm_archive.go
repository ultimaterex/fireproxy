package api

import (
	"context"
	"errors"
	"fireproxy/pkg/alarmarchive"
	"fireproxy/server/internal/agenthub"
	"net/http"
	"time"
)

type AlarmArchiveSource interface {
	QueryAlarmArchive(context.Context) (alarmarchive.Snapshot, uint64, error)
	ConnectionGeneration() uint64
	Info() agenthub.AgentInfo
}

func (s *Server) alarmArchiveSource() AlarmArchiveSource {
	if s.AlarmArchiveSource != nil {
		return s.AlarmArchiveSource
	}
	if s.AgentHub != nil {
		return s.AgentHub
	}
	return nil
}
func (s *Server) getAlarmArchiveCapabilities(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "invalid archive membership query", 400)
		return
	}
	available, reason := false, "agent-offline"
	if source := s.alarmArchiveSource(); source != nil {
		info := source.Info()
		if info.Online {
			if info.AlarmArchiveV1 {
				available, reason = true, "ready"
			} else {
				reason = "agent-upgrade-required"
			}
		}
	}
	writeJSON(w, 200, map[string]any{"available": available, "reason": reason, "max_records": alarmarchive.MaxRecords, "coverage": alarmarchive.Coverage})
}
func (s *Server) getAgentAlarmArchive(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "invalid archive membership query", 400)
		return
	}
	source := s.alarmArchiveSource()
	if source == nil {
		alarmArchiveError(w, agenthub.ErrAlarmArchiveOffline)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	identityToken := s.FWApp.BeginCaptureIdentity()
	snapshot, generation, err := source.QueryAlarmArchive(ctx)
	if err != nil {
		alarmArchiveError(w, err)
		return
	}
	identity := snapshot.SourceIdentity
	if identity == nil {
		alarmArchiveError(w, alarmarchive.ErrMalformed)
		return
	}
	if snapshot.Validate() != nil {
		alarmArchiveError(w, alarmarchive.ErrMalformed)
		return
	}
	if generation == 0 || source.ConnectionGeneration() != generation {
		alarmArchiveError(w, agenthub.ErrAlarmArchiveOffline)
		return
	}
	binding := s.FWApp.CompareCaptureIdentity(identityToken, identity, generation)
	snapshot.SourceIdentity = nil
	if generation == 0 || source.ConnectionGeneration() != generation {
		alarmArchiveError(w, agenthub.ErrAlarmArchiveOffline)
		return
	}
	if !s.FWApp.CaptureIdentityCurrent(identityToken) {
		binding = s.FWApp.CompareCaptureIdentity(identityToken, nil, generation)
	}
	writeJSON(w, 200, map[string]any{"snapshot": snapshot, "generation": generation, "capture_binding": binding})
}
func alarmArchiveError(w http.ResponseWriter, err error) {
	status, code := 502, "archive-membership-unavailable"
	switch {
	case errors.Is(err, agenthub.ErrAlarmArchiveOffline):
		status, code = 503, "agent-offline"
	case errors.Is(err, agenthub.ErrAlarmArchiveUnsupported):
		status, code = 503, "agent-upgrade-required"
	case errors.Is(err, agenthub.ErrAlarmArchiveBusy):
		status, code = 409, "agent-busy"
	case errors.Is(err, agenthub.ErrAlarmArchiveTimeout):
		status, code = 504, "agent-timeout"
	case errors.Is(err, alarmarchive.ErrMalformed):
		code = "archive-membership-malformed"
	}
	writeJSON(w, status, map[string]any{"error": code})
}

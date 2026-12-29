package api

import (
	"context"
	"errors"
	"fireproxy/pkg/scantasks"
	"fireproxy/server/internal/agenthub"
	"net/http"
	"time"
)

type ScanTasksSource interface {
	QueryScanTasks(context.Context) (scantasks.Snapshot, uint64, error)
	ConnectionGeneration() uint64
	Info() agenthub.AgentInfo
}

func (s *Server) scanTasksSource() ScanTasksSource {
	if s.ScanTasksSource != nil {
		return s.ScanTasksSource
	}
	if s.AgentHub != nil {
		return s.AgentHub
	}
	return nil
}
func (s *Server) getScanTasksCapabilities(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "invalid scan metadata query", 400)
		return
	}
	available, reason := false, "agent-offline"
	if source := s.scanTasksSource(); source != nil {
		info := source.Info()
		if info.Online {
			if info.ScanTasksV1 {
				available, reason = true, "ready"
			} else {
				reason = "agent-upgrade-required"
			}
		}
	}
	writeJSON(w, 200, map[string]any{"available": available, "reason": reason, "max_tasks": scantasks.MaxTasks, "max_source_bytes": scantasks.MaxSourceBytes, "coverage": scantasks.Coverage})
}
func (s *Server) getAgentScanTasks(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "invalid scan metadata query", 400)
		return
	}
	source := s.scanTasksSource()
	if source == nil {
		scanTasksError(w, agenthub.ErrScanTasksOffline)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	identityToken := s.FWApp.BeginCaptureIdentity()
	snapshot, generation, err := source.QueryScanTasks(ctx)
	if err != nil {
		scanTasksError(w, err)
		return
	}
	identity := snapshot.SourceIdentity
	if !source.Info().ScanSourceIdentityV1 {
		identity = nil
		snapshot.SourceIdentity = nil
	} else if identity == nil {
		scanTasksError(w, scantasks.ErrMalformed)
		return
	}
	if snapshot.Validate() != nil {
		scanTasksError(w, scantasks.ErrMalformed)
		return
	}
	if generation == 0 || source.ConnectionGeneration() != generation {
		scanTasksError(w, agenthub.ErrScanTasksOffline)
		return
	}
	binding := s.FWApp.CompareCaptureIdentity(identityToken, identity, generation)
	snapshot.SourceIdentity = nil
	if generation == 0 || source.ConnectionGeneration() != generation {
		scanTasksError(w, agenthub.ErrScanTasksOffline)
		return
	}
	if !s.FWApp.CaptureIdentityCurrent(identityToken) {
		binding = s.FWApp.CompareCaptureIdentity(identityToken, nil, generation)
	}
	writeJSON(w, 200, map[string]any{"snapshot": snapshot, "generation": generation, "capture_binding": binding})
}
func scanTasksError(w http.ResponseWriter, err error) {
	status, code := 502, "stored-scan-metadata-unavailable"
	switch {
	case errors.Is(err, agenthub.ErrScanTasksOffline):
		status, code = 503, "agent-offline"
	case errors.Is(err, agenthub.ErrScanTasksUnsupported):
		status, code = 503, "agent-upgrade-required"
	case errors.Is(err, agenthub.ErrScanTasksBusy):
		status, code = 409, "agent-busy"
	case errors.Is(err, agenthub.ErrScanTasksTimeout):
		status, code = 504, "agent-timeout"
	case errors.Is(err, scantasks.ErrMalformed):
		code = "stored-scan-metadata-malformed"
	}
	writeJSON(w, status, map[string]any{"error": code})
}

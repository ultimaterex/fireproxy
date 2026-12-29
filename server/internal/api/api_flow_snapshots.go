package api

import (
	"context"
	"errors"
	"fireproxy/pkg/flowread"
	"fireproxy/server/internal/agenthub"
	"fireproxy/server/internal/flowcache"
	"net/http"
	"strconv"
	"time"
)

type FlowSnapshotSource interface {
	QueryFlows(context.Context, flowread.Query) (flowread.Snapshot, uint64, error)
	ConnectionGeneration() uint64
	Info() agenthub.AgentInfo
}

func (s *Server) flowSource() FlowSnapshotSource {
	if s.FlowSource != nil {
		return s.FlowSource
	}
	if s.AgentHub != nil {
		return s.AgentHub
	}
	return nil
}
func (s *Server) flowCache() (*flowcache.Store, error) {
	s.flowSnapshotMu.Lock()
	defer s.flowSnapshotMu.Unlock()
	if s.FlowSnapshots != nil {
		return s.FlowSnapshots, nil
	}
	store, err := flowcache.New()
	if err == nil {
		s.FlowSnapshots = store
	}
	return store, err
}
func (s *Server) getFlowSnapshotCapabilities(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	available, reason := false, "agent-offline"
	if source := s.flowSource(); source != nil {
		info := source.Info()
		if info.Online {
			if info.FlowSnapshotV1 {
				available, reason = true, "ready"
			} else {
				reason = "agent-upgrade-required"
			}
		}
	}
	writeJSON(w, 200, map[string]any{"available": available, "reason": reason, "max_records": flowread.MaxRecords, "max_window_ms": 24 * 3600000, "idle_ttl_seconds": int(flowcache.IdleTTL.Seconds())})
}
func (s *Server) captureFlowSnapshot(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	values := r.URL.Query()
	q := flowread.Query{Scope: values.Get("scope"), Outcome: values.Get("outcome"), Device: values.Get("device")}
	var err error
	q.Begin, err = strconv.ParseInt(values.Get("begin"), 10, 64)
	if err != nil {
		flowSnapshotError(w, flowread.ErrInvalid)
		return
	}
	q.End, err = strconv.ParseInt(values.Get("end"), 10, 64)
	if err != nil {
		flowSnapshotError(w, flowread.ErrInvalid)
		return
	}
	q, err = q.Normalize(time.Now())
	if err != nil {
		flowSnapshotError(w, err)
		return
	}
	source := s.flowSource()
	if source == nil {
		flowSnapshotError(w, agenthub.ErrFlowOffline)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	snapshot, generation, err := source.QueryFlows(ctx, q)
	if err != nil {
		flowSnapshotError(w, err)
		return
	}
	if snapshot.Validate(q) != nil {
		flowSnapshotError(w, flowread.ErrMalformed)
		return
	}
	cache, err := s.flowCache()
	if err != nil {
		flowSnapshotError(w, err)
		return
	}
	id, err := cache.Put(snapshot, generation)
	if err != nil {
		flowSnapshotError(w, err)
		return
	}
	page, err := cache.Page(id, source.ConnectionGeneration(), "", "", 25)
	if err != nil {
		flowSnapshotError(w, err)
		return
	}
	writeJSON(w, 200, page)
}
func (s *Server) flowCacheContext() (*flowcache.Store, uint64, error) {
	cache, err := s.flowCache()
	if err != nil {
		return nil, 0, err
	}
	source := s.flowSource()
	if source == nil {
		return nil, 0, agenthub.ErrFlowOffline
	}
	return cache, source.ConnectionGeneration(), nil
}
func (s *Server) getFlowSnapshotPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	limit := 25
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			flowSnapshotError(w, flowcache.ErrCursor)
			return
		}
		limit = n
	}
	cache, generation, err := s.flowCacheContext()
	if err != nil {
		flowSnapshotError(w, err)
		return
	}
	page, err := cache.Page(r.PathValue("snapshot"), generation, r.URL.Query().Get("q"), r.URL.Query().Get("cursor"), limit)
	if err != nil {
		flowSnapshotError(w, err)
		return
	}
	writeJSON(w, 200, page)
}
func (s *Server) getFlowSnapshotAll(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	cache, generation, err := s.flowCacheContext()
	if err != nil {
		flowSnapshotError(w, err)
		return
	}
	all, err := cache.All(r.PathValue("snapshot"), generation)
	if err != nil {
		flowSnapshotError(w, err)
		return
	}
	writeJSON(w, 200, all)
}
func (s *Server) getFlowSnapshotRecord(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	cache, generation, err := s.flowCacheContext()
	if err != nil {
		flowSnapshotError(w, err)
		return
	}
	detail, err := cache.Detail(r.PathValue("snapshot"), r.PathValue("record"), generation)
	if err != nil {
		flowSnapshotError(w, err)
		return
	}
	writeJSON(w, 200, detail)
}
func flowSnapshotError(w http.ResponseWriter, err error) {
	code, reason := 502, "incomplete"
	switch {
	case errors.Is(err, flowread.ErrInvalid), errors.Is(err, flowcache.ErrCursor):
		code, reason = 400, "invalid-query-or-cursor"
	case errors.Is(err, flowread.ErrLimit):
		code, reason = 422, "snapshot-limit"
	case errors.Is(err, flowcache.ErrExpired):
		code, reason = 410, "snapshot-expired"
	case errors.Is(err, flowcache.ErrSourceChanged):
		code, reason = 410, "source-changed"
	case errors.Is(err, agenthub.ErrFlowUnsupported):
		code, reason = 503, "agent-upgrade-required"
	case errors.Is(err, agenthub.ErrFlowOffline):
		code, reason = 503, "agent-offline"
	case errors.Is(err, agenthub.ErrFlowBusy):
		code, reason = 409, "snapshot-busy"
	case errors.Is(err, agenthub.ErrFlowTimeout):
		code, reason = 504, "snapshot-timeout"
	case errors.Is(err, flowread.ErrUnavailable):
		reason = "feeds-unavailable"
	}
	writeJSON(w, code, map[string]any{"error": reason})
}

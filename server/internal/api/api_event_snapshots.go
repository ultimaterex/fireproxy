package api

import (
	"context"
	"errors"
	"fireproxy/pkg/eventread"
	"fireproxy/server/internal/agenthub"
	"fireproxy/server/internal/eventcache"
	"net/http"
	"strconv"
	"time"
)

type EventSnapshotSource interface {
	QueryEvents(context.Context, eventread.Query) (eventread.Snapshot, uint64, error)
	ConnectionGeneration() uint64
	Info() agenthub.AgentInfo
}

func (s *Server) eventSource() EventSnapshotSource {
	if s.EventSource != nil {
		return s.EventSource
	}
	if s.AgentHub != nil {
		return s.AgentHub
	}
	return nil
}
func (s *Server) eventCache() (*eventcache.Store, error) {
	s.eventSnapshotMu.Lock()
	defer s.eventSnapshotMu.Unlock()
	if s.EventSnapshots != nil {
		return s.EventSnapshots, nil
	}
	store, err := eventcache.New()
	if err == nil {
		s.EventSnapshots = store
	}
	return store, err
}
func (s *Server) getEventSnapshotCapabilities(w http.ResponseWriter, r *http.Request) {
	if !validEventSnapshotQuery(r) {
		w.Header().Set("Cache-Control", "no-store")
		eventSnapshotError(w, eventread.ErrInvalid)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	available, reason := false, "agent-offline"
	if source := s.eventSource(); source != nil {
		info := source.Info()
		if info.Online {
			if info.EventSnapshotV1 {
				available, reason = true, "ready"
			} else {
				reason = "agent-upgrade-required"
			}
		}
	}
	writeJSON(w, 200, map[string]any{"available": available, "reason": reason, "max_records": eventread.MaxRecords, "max_window_ms": eventread.MaxWindowMS, "idle_ttl_seconds": int(eventcache.IdleTTL.Seconds())})
}
func (s *Server) captureEventSnapshot(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	values := r.URL.Query()
	allowed := map[string]bool{"source": true, "scope": true, "begin": true, "end": true}
	for key, entries := range values {
		if !allowed[key] || len(entries) != 1 {
			eventSnapshotError(w, eventread.ErrInvalid)
			return
		}
	}
	q := eventread.Query{Source: values.Get("source"), Scope: values.Get("scope")}
	var err error
	if q.Scope == "window" {
		q.Begin, err = strconv.ParseInt(values.Get("begin"), 10, 64)
		if err != nil {
			eventSnapshotError(w, eventread.ErrInvalid)
			return
		}
		q.End, err = strconv.ParseInt(values.Get("end"), 10, 64)
		if err != nil {
			eventSnapshotError(w, eventread.ErrInvalid)
			return
		}
	} else if values.Has("begin") || values.Has("end") {
		eventSnapshotError(w, eventread.ErrInvalid)
		return
	}
	q, err = q.Normalize(time.Now())
	if err != nil {
		eventSnapshotError(w, err)
		return
	}
	source := s.eventSource()
	if source == nil {
		eventSnapshotError(w, agenthub.ErrEventOffline)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	identityToken := s.FWApp.BeginCaptureIdentity()
	snapshot, generation, err := source.QueryEvents(ctx, q)
	if err != nil {
		eventSnapshotError(w, err)
		return
	}
	identity := snapshot.SourceIdentity
	if !source.Info().EventSourceIdentityV1 {
		identity = nil
		snapshot.SourceIdentity = nil
	} else if identity == nil {
		eventSnapshotError(w, eventread.ErrMalformed)
		return
	}
	if snapshot.Validate(q) != nil {
		eventSnapshotError(w, eventread.ErrMalformed)
		return
	}
	cache, err := s.eventCache()
	if err != nil {
		eventSnapshotError(w, err)
		return
	}
	if source.ConnectionGeneration() != generation {
		eventSnapshotError(w, agenthub.ErrEventOffline)
		return
	}
	binding := s.FWApp.CompareCaptureIdentity(identityToken, identity, generation)
	snapshot.SourceIdentity = nil
	id, err := cache.PutBound(snapshot, generation, binding, func() bool { return s.FWApp.CaptureIdentityCurrent(identityToken) })
	if err != nil {
		eventSnapshotError(w, err)
		return
	}
	page, err := cache.Page(id, source.ConnectionGeneration(), "", "", 25)
	if err != nil {
		eventSnapshotError(w, err)
		return
	}
	writeJSON(w, 200, page)
}
func (s *Server) eventCacheContext() (*eventcache.Store, uint64, error) {
	cache, err := s.eventCache()
	if err != nil {
		return nil, 0, err
	}
	source := s.eventSource()
	if source == nil {
		return nil, 0, agenthub.ErrEventOffline
	}
	return cache, source.ConnectionGeneration(), nil
}
func (s *Server) getEventSnapshotPage(w http.ResponseWriter, r *http.Request) {
	if !validEventSnapshotQuery(r, "q", "cursor", "limit") {
		w.Header().Set("Cache-Control", "no-store")
		eventSnapshotError(w, eventread.ErrInvalid)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	limit := 25
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			eventSnapshotError(w, eventcache.ErrCursor)
			return
		}
		limit = n
	}
	cache, generation, err := s.eventCacheContext()
	if err != nil {
		eventSnapshotError(w, err)
		return
	}
	page, err := cache.Page(r.PathValue("snapshot"), generation, r.URL.Query().Get("q"), r.URL.Query().Get("cursor"), limit)
	if err != nil {
		eventSnapshotError(w, err)
		return
	}
	writeJSON(w, 200, page)
}
func (s *Server) getEventSnapshotAll(w http.ResponseWriter, r *http.Request) {
	if !validEventSnapshotQuery(r) {
		w.Header().Set("Cache-Control", "no-store")
		eventSnapshotError(w, eventread.ErrInvalid)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	cache, generation, err := s.eventCacheContext()
	if err != nil {
		eventSnapshotError(w, err)
		return
	}
	all, err := cache.All(r.PathValue("snapshot"), generation)
	if err != nil {
		eventSnapshotError(w, err)
		return
	}
	writeJSON(w, 200, all)
}
func (s *Server) getEventSnapshotRecord(w http.ResponseWriter, r *http.Request) {
	if !validEventSnapshotQuery(r) {
		w.Header().Set("Cache-Control", "no-store")
		eventSnapshotError(w, eventread.ErrInvalid)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	cache, generation, err := s.eventCacheContext()
	if err != nil {
		eventSnapshotError(w, err)
		return
	}
	detail, err := cache.Detail(r.PathValue("snapshot"), r.PathValue("record"), generation)
	if err != nil {
		eventSnapshotError(w, err)
		return
	}
	writeJSON(w, 200, detail)
}
func eventSnapshotError(w http.ResponseWriter, err error) {
	code, reason := 502, "incomplete"
	switch {
	case errors.Is(err, eventread.ErrInvalid), errors.Is(err, eventcache.ErrCursor):
		code, reason = 400, "invalid-query-or-cursor"
	case errors.Is(err, eventread.ErrLimit):
		code, reason = 422, "snapshot-limit"
	case errors.Is(err, eventcache.ErrExpired):
		code, reason = 410, "snapshot-expired"
	case errors.Is(err, eventcache.ErrSourceChanged):
		code, reason = 410, "source-changed"
	case errors.Is(err, agenthub.ErrEventUnsupported):
		code, reason = 503, "agent-upgrade-required"
	case errors.Is(err, agenthub.ErrEventOffline):
		code, reason = 503, "agent-offline"
	case errors.Is(err, agenthub.ErrEventBusy):
		code, reason = 409, "snapshot-busy"
	case errors.Is(err, agenthub.ErrEventTimeout):
		code, reason = 504, "snapshot-timeout"
	case errors.Is(err, eventread.ErrUnavailable):
		reason = "feeds-unavailable"
	}
	writeJSON(w, code, map[string]any{"error": reason})
}

func validEventSnapshotQuery(r *http.Request, keys ...string) bool {
	allowed := map[string]bool{}
	for _, key := range keys {
		allowed[key] = true
	}
	for key, values := range r.URL.Query() {
		if !allowed[key] || len(values) != 1 {
			return false
		}
	}
	return true
}

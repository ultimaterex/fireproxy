package api

import (
	"net/http"
	"strconv"
	"time"
)

func (s *Server) getFWAppEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	source := r.URL.Query().Get("source")
	begin, e1 := strconv.ParseInt(r.URL.Query().Get("begin"), 10, 64)
	end, e2 := strconv.ParseInt(r.URL.Query().Get("end"), 10, 64)
	if (source != "system" && source != "activity") || e1 != nil || e2 != nil || begin <= 0 || end <= begin || end > time.Now().Add(time.Minute).UnixMilli() || end-begin > 31*86400000 {
		http.Error(w, "invalid event query", http.StatusBadRequest)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	view, err := svc.GetUpstreamEvents(r.Context(), source, begin, end)
	if err != nil {
		http.Error(w, "upstream events unavailable", http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

package api

import "net/http"

func (s *Server) getFWAppAccess(w http.ResponseWriter, r *http.Request) {
	svc := s.fwApp()
	w.Header().Set("Cache-Control", "no-store")
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	view, err := svc.ListAccess(r.Context())
	if err != nil {
		http.Error(w, "access unavailable", http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

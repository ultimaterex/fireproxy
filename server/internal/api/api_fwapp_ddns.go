package api

import "net/http"

func (s *Server) getFWAppDDNS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	view, err := svc.ListDDNS(r.Context())
	if err != nil {
		http.Error(w, "DDNS unavailable", http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

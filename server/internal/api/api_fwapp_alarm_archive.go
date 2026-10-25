package api

import "net/http"

func (s *Server) getFWAppAlarmArchive(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetAlarmArchive(r.Context())
	if err != nil {
		http.Error(w, "archived alarm summaries unavailable", 502)
		return
	}
	writeJSON(w, 200, view)
}

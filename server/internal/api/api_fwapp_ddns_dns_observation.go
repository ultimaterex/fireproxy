package api

import (
	"errors"
	"net/http"

	"fireproxy/server/internal/fwapp"
)

func (s *Server) getFWAppDDNSDNSObservation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "DNS observation accepts no hostname or query parameters", 400)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetDDNSDNSObservation(r.Context())
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrDDNSDNSObservationChanged) || errors.Is(err, fwapp.ErrNotPaired) {
			code = 409
		}
		http.Error(w, "DDNS DNS observation unavailable", code)
		return
	}
	writeJSON(w, 200, view)
}

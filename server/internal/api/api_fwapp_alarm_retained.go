package api

import (
	"errors"
	"fireproxy/server/internal/fwapp"
	"net/http"
)

func (s *Server) getFWAppRetainedAlarms(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 1 || len(r.URL.Query()["state"]) != 1 {
		http.Error(w, "invalid retained alarm state", 400)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetRetainedAlarms(r.Context(), r.URL.Query().Get("state"))
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrRetainedAlarmsInvalid) {
			code = 400
		}
		http.Error(w, "retained alarm capture unavailable", code)
		return
	}
	writeJSON(w, 200, view)
}

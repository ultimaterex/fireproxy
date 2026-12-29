package api

import (
	"errors"
	"fireproxy/server/internal/fwapp"
	"net/http"
	"strconv"
)

func (s *Server) alarmDetail(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid alarm id", http.StatusBadRequest)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "alarm detail unavailable", http.StatusServiceUnavailable)
		return
	}
	alarm, err := svc.GetAlarmDetail(r.Context(), id)
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, fwapp.ErrNotPaired) {
			code = http.StatusConflict
		}
		http.Error(w, "alarm detail unavailable", code)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"alarm": alarm})
}

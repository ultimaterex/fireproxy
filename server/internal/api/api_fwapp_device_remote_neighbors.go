package api

import (
	"fireproxy/server/internal/fwapp"
	"net/http"
)

func (s *Server) getFWAppDeviceRemoteNeighbors(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if len(r.URL.Query()) != 0 {
		http.Error(w, "invalid query", http.StatusBadRequest)
		return
	}
	mac, err := fwapp.ParseMAC(r.PathValue("mac"))
	if err != nil {
		http.Error(w, "invalid device", http.StatusBadRequest)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	view, err := svc.GetDeviceRemoteNeighbors(r.Context(), mac)
	if err != nil {
		http.Error(w, "remote neighbors unavailable", http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

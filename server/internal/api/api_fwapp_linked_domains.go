package api

import (
	"net"
	"net/http"
	"strings"
)

func (s *Server) getFWAppLinkedDomains(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	v := q["ip"]
	if len(q) != 1 || len(v) != 1 {
		http.Error(w, "invalid query", http.StatusBadRequest)
		return
	}
	target := strings.TrimSpace(v[0])
	ip := net.ParseIP(target)
	if ip == nil || ip.IsUnspecified() {
		http.Error(w, "invalid address", http.StatusBadRequest)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	out, err := svc.GetLinkedDomains(r.Context(), target)
	if err != nil {
		http.Error(w, "linked names unavailable", http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

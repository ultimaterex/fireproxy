package api

import (
	"errors"
	"net/http"
	"strconv"

	"fireproxy/server/internal/fwapp"
)

func (s *Server) getFWAppACLMatch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	query := r.URL.Query()
	allowed := map[string]bool{"local_mac": true, "local_port": true, "remote_type": true, "remote_value": true, "remote_port": true, "protocol": true, "direction": true}
	for key, values := range query {
		if !allowed[key] || len(values) != 1 {
			http.Error(w, "invalid ACL match query", 400)
			return
		}
	}
	localPort, e1 := strconv.Atoi(query.Get("local_port"))
	remotePort, e2 := strconv.Atoi(query.Get("remote_port"))
	if e1 != nil || e2 != nil {
		http.Error(w, "invalid ACL match query", 400)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", 503)
		return
	}
	view, err := svc.GetACLMatch(r.Context(), fwapp.ACLMatchRequest{LocalMAC: query.Get("local_mac"), LocalPort: localPort, RemoteType: query.Get("remote_type"), RemoteValue: query.Get("remote_value"), RemotePort: remotePort, Protocol: query.Get("protocol"), Direction: query.Get("direction")})
	if err != nil {
		code := 502
		if errors.Is(err, fwapp.ErrACLMatchInvalid) {
			code = 400
		}
		http.Error(w, "ACL rule match unavailable", code)
		return
	}
	writeJSON(w, 200, view)
}

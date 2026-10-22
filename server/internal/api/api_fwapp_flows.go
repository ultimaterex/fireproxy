package api

import (
	"fireproxy/server/internal/fwapp"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

var flowQueryMAC = regexp.MustCompile(`(?i)^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)

func (s *Server) getFWAppFlows(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := fwapp.FlowQuery{Scope: r.URL.Query().Get("scope"), Outcome: r.URL.Query().Get("outcome"), Device: r.URL.Query().Get("device")}
	var e1, e2 error
	q.Begin, e1 = strconv.ParseInt(r.URL.Query().Get("begin"), 10, 64)
	q.End, e2 = strconv.ParseInt(r.URL.Query().Get("end"), 10, 64)
	if e1 != nil || e2 != nil || (q.Scope != "network" && q.Scope != "local") || (q.Outcome != "all" && q.Outcome != "observed" && q.Outcome != "blocked") || (q.Device != "" && !flowQueryMAC.MatchString(q.Device)) || q.Begin <= 0 || q.End <= q.Begin || q.End-q.Begin > 31*86400000 || q.End > time.Now().Add(time.Minute).UnixMilli() {
		http.Error(w, "invalid flow query", http.StatusBadRequest)
		return
	}
	svc := s.fwApp()
	if svc == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	view, err := svc.GetFlows(r.Context(), q)
	if err != nil {
		http.Error(w, "flow observations unavailable", http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

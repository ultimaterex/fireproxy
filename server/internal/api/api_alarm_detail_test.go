package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAlarmDetailUnavailableAndInvalid(t *testing.T) {
	for _, tc := range []struct {
		id     string
		status int
	}{{"bad", 400}, {"0", 400}, {"-1", 400}, {"240", 503}} {
		r := httptest.NewRequest(http.MethodGet, "/v1/alarms/"+tc.id, nil)
		r.SetPathValue("id", tc.id)
		w := httptest.NewRecorder()
		(&Server{}).alarmDetail(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s: %d", tc.id, w.Code)
		}
	}
}

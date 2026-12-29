package api

import (
	"bufio"
	"context"
	"fireproxy/pkg/snapshot"
	"fireproxy/server/internal/store"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMetricsStreamInitialFrameAndDisconnect(t *testing.T) {
	mem := store.NewMemoryStore(10)
	mem.Add(snapshot.Snapshot{TS: 100, Ifaces: map[string]snapshot.IfaceStats{"eth0": {RxBytes: 100, TxBytes: 100}}})
	mem.Add(snapshot.Snapshot{TS: 101, Ifaces: map[string]snapshot.IfaceStats{"eth0": {RxBytes: 125100, TxBytes: 625100}}})
	done := make(chan struct{})
	s := &Server{Store: mem}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { defer close(done); s.metricsStream(w, r) }))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatal(res.Header)
	}
	scan := bufio.NewScanner(res.Body)
	found := false
	for scan.Scan() {
		if strings.HasPrefix(scan.Text(), "data:") {
			found = strings.Contains(scan.Text(), `"rates"`) && strings.Contains(scan.Text(), `"source":"agent"`)
			break
		}
	}
	if !found {
		t.Fatal("missing agent rates")
	}
	cancel()
	res.Body.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("stream did not stop")
	}
}
func TestMetricsStreamMissingAgentIsNotZero(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := httptest.NewRequest(http.MethodGet, "/v1/metrics/stream", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { defer close(done); (&Server{}).metricsStream(w, r) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	<-done
	if !strings.Contains(w.Body.String(), `"state":"unavailable"`) || strings.Contains(w.Body.String(), `"rates"`) {
		t.Fatal(w.Body.String())
	}
}

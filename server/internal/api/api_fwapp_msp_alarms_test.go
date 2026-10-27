package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"fireproxy/server/internal/auth"
	"fireproxy/server/internal/fwapp"
	"fireproxy/server/internal/mspalarms"
)

type mspAPIFake struct {
	calls  int
	mode   string
	onRead func()
}

func (f *mspAPIFake) Capture(_ context.Context, gid, period, state string, now time.Time) (mspalarms.Capture, error) {
	f.calls++
	if gid != "00000000-0000-0000-0000-000000000001" || period != "24h" || state != "active" {
		panic("MSP query escaped paired identity or explicit scope")
	}
	if f.onRead != nil {
		f.onRead()
	}
	if f.mode == "raw-error" {
		return mspalarms.Capture{}, errors.New("SECRET token and configured origin")
	}
	result := mspalarms.Capture{Source: mspalarms.Source, Coverage: mspalarms.Coverage, Period: period, State: state, Begin: now.Unix() - 86400, End: now.Unix(), Pages: 1, SourceRows: 1, Alarms: []mspalarms.Alarm{{AID: 1, TypeCode: 5, Message: "Synthetic device", Timestamp: float64(now.Unix() - 1)}}, TraversalComplete: true, StartedAt: now.UTC().Format(time.RFC3339Nano), ReadAt: now.UTC().Format(time.RFC3339Nano), MaxRecords: mspalarms.MaxRecords, MaxPages: mspalarms.MaxPages}
	if f.mode == "partial" {
		result.TraversalComplete = false
		result.FailureReason = "source-auth-denied"
		return result, mspalarms.ErrUnavailable
	}
	if f.mode == "forged" {
		result.SourceRows = 0
	}
	return result, nil
}

func mspAPIService(t *testing.T) *fwapp.Service {
	t.Helper()
	vault := &fwapp.CredentialVault{Store: fwapp.NewMemStore(), Key: []byte(strings.Repeat("k", 32))}
	if err := vault.Save(fwapp.Creds{Gid: "00000000-0000-0000-0000-000000000001", SymKey: strings.Repeat("s", 32)}); err != nil {
		t.Fatal(err)
	}
	svc := fwapp.NewServiceWithVault(vault, nil)
	svc.SetSendFn(func(context.Context, fwapp.Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("LAN operation attempted")
		return nil, nil
	})
	return svc
}

func TestMSPAlarmAPIExplicitScopePartialFailuresAndIdentity(t *testing.T) {
	svc := mspAPIService(t)
	fake := &mspAPIFake{}
	svc.SetMSPAlarmReader(fake)
	_, mux, _ := fwAppHistServer(t, svc, nil)
	const path = "/v1/fw-app/alarms/msp"
	request := func(method, target string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(method, target, nil))
		return rr
	}
	for _, query := range []string{"", "?period=24h&state=active&gid=other", "?period=24h&period=7d&state=active", "?period=forever&state=active", "?period=24h&state=reviewed", "?period=24h&state=active&cursor=opaque"} {
		if rr := request("GET", path+query); rr.Code != 400 || fake.calls != 0 {
			t.Fatalf("invalid query reached source: %d %s", rr.Code, rr.Body.String())
		}
	}
	target := path + "?period=24h&state=active"
	rr := request("GET", target)
	if rr.Code != 200 || rr.Header().Get("Cache-Control") != "no-store" || !strings.Contains(rr.Body.String(), `"traversal_complete":true`) || strings.Contains(rr.Body.String(), "00000000-") {
		t.Fatalf("capture %d %s", rr.Code, rr.Body.String())
	}
	fake.mode = "partial"
	rr = request("GET", target)
	if rr.Code != 502 || !strings.Contains(rr.Body.String(), `"result":`) || !strings.Contains(rr.Body.String(), `"traversal_complete":false`) || !strings.Contains(rr.Body.String(), "source-auth-denied") {
		t.Fatalf("partial %d %s", rr.Code, rr.Body.String())
	}
	for _, mode := range []string{"raw-error", "forged"} {
		fake.mode = mode
		rr = request("GET", target)
		if rr.Code != 502 || strings.Contains(rr.Body.String(), "SECRET") || strings.Contains(rr.Body.String(), `"result":`) {
			t.Fatalf("unsafe failure %s: %s", mode, rr.Body.String())
		}
	}
	before := fake.calls
	if rr := request("POST", target); rr.Code != 405 || fake.calls != before {
		t.Fatal("MSP write route exposed")
	}
	rr = httptest.NewRecorder()
	(&auth.Middleware{}).Handler(mux).ServeHTTP(rr, httptest.NewRequest("GET", target, nil))
	if rr.Code != 401 || fake.calls != before {
		t.Fatal("unauthenticated MSP source read")
	}
	fake.mode = ""
	fake.onRead = func() {
		if err := svc.Unpair(); err != nil {
			t.Fatal(err)
		}
	}
	rr = request("GET", target)
	if rr.Code != 409 || strings.Contains(rr.Body.String(), "Synthetic device") || strings.Contains(rr.Body.String(), `"result":`) {
		t.Fatalf("previous pairing data escaped %d %s", rr.Code, rr.Body.String())
	}
}

func TestMSPAlarmAPIUnconfiguredIsExplicit(t *testing.T) {
	_, mux, _ := fwAppHistServer(t, mspAPIService(t), nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/fw-app/alarms/msp?period=24h&state=active", nil))
	if rr.Code != 503 || !strings.Contains(rr.Body.String(), "msp-not-configured") {
		t.Fatalf("%d %s", rr.Code, rr.Body.String())
	}
}

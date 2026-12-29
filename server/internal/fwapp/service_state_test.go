package fwapp

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"
)

func makeTestPairedVault(t *testing.T) *CredentialVault {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	sym := make([]byte, 32)
	if _, err := rand.Read(sym); err != nil {
		t.Fatal(err)
	}
	v := &CredentialVault{Store: NewMemStore(), Key: key}
	if err := v.Save(Creds{
		BoxIP:  "192.0.2.1",
		Gid:    "test-gid",
		SymKey: base64.StdEncoding.EncodeToString(sym),
	}); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestNewServiceInitializesStateFromVault(t *testing.T) {
	v := makeTestPairedVault(t)
	svc := NewServiceWithVault(v, nil)
	svc.mu.Lock()
	rawState := svc.state
	svc.mu.Unlock()
	if rawState != "ready" {
		t.Fatalf("expected internal state ready when vault has creds, got %q", rawState)
	}
	st := svc.Status()
	if !st.Paired || st.State != "ready" {
		t.Fatalf("unexpected status: %+v", st)
	}
}

func TestUnpairDuringInFlightPingDoesNotOverwriteState(t *testing.T) {
	v := makeTestPairedVault(t)
	inPing := make(chan struct{})
	release := make(chan struct{})
	var inPingOnce sync.Once // pingOnce retries; only signal the first attempt
	lan := &LANClient{
		HTTP: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				inPingOnce.Do(func() { close(inPing) })
				<-release
				return nil, errors.New("connection refused")
			}),
		},
	}
	svc := NewServiceWithVault(v, lan)

	pingDone := make(chan error, 1)
	go func() {
		_, err := svc.Ping(context.Background())
		pingDone <- err
	}()
	<-inPing
	if err := svc.Unpair(); err != nil {
		t.Fatalf("Unpair: %v", err)
	}
	close(release)
	err := <-pingDone
	if !errors.Is(err, ErrNotPaired) {
		t.Fatalf("expected ErrNotPaired after concurrent Unpair, got %v", err)
	}
	svc.mu.Lock()
	rawState := svc.state
	lastErr := svc.lastErr
	svc.mu.Unlock()
	if rawState != "unpaired" || lastErr != "" {
		t.Fatalf("stale Ping overwrote state after Unpair: state=%q lastErr=%q", rawState, lastErr)
	}
	st := svc.Status()
	if st.Paired || st.State != "unpaired" {
		t.Fatalf("unexpected status after Unpair: %+v", st)
	}
}

func TestUnpairCancelsInFlightSpeedtestAndClearsJobs(t *testing.T) {
	v := makeTestPairedVault(t)
	inReq := make(chan struct{})
	reqCanceled := make(chan struct{})
	var inReqOnce, canceledOnce sync.Once
	lan := &LANClient{
		HTTP: &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				inReqOnce.Do(func() { close(inReq) })
				<-r.Context().Done()
				canceledOnce.Do(func() { close(reqCanceled) })
				return nil, r.Context().Err()
			}),
		},
	}
	svc := NewServiceWithVault(v, lan)
	doneCalled := make(chan SpeedtestJob, 1)
	svc.OnSpeedtestDone = func(job SpeedtestJob) {
		doneCalled <- job
	}

	job, _, err := svc.StartSpeedtest("wan-1", "")
	if err != nil {
		t.Fatalf("StartSpeedtest: %v", err)
	}
	select {
	case <-inReq:
	case <-time.After(time.Second):
		t.Fatal("speedtest worker never started LAN request")
	}

	if err := svc.Unpair(); err != nil {
		t.Fatalf("Unpair: %v", err)
	}
	select {
	case <-reqCanceled:
	case <-time.After(time.Second):
		t.Fatal("Unpair did not cancel in-flight speedtest context")
	}
	if _, ok := svc.SpeedtestJobStatus(job.ID); ok {
		t.Fatal("Unpair did not clear speedJobs")
	}
	select {
	case j := <-doneCalled:
		t.Fatalf("OnSpeedtestDone should not fire after Unpair: %+v", j)
	case <-time.After(50 * time.Millisecond):
	}
	svc.mu.Lock()
	rawState := svc.state
	svc.mu.Unlock()
	if rawState != "unpaired" {
		t.Fatalf("stale speedtest overwrote state after Unpair: %q", rawState)
	}
}

package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func scanManagementInit(state string, stamp int) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{"hosts":[{"mac":"02:00:00:00:00:01","name":"Synthetic device","password":"SECRET"}],"weakPasswordScanResult":{"tasks":{"02:00:00:00:00:01":{"ts":%d,"state":%q,"results":[]}}}}`, stamp, state))
}
func scanManagementService(t *testing.T) (*Service, *json.RawMessage) {
	t.Helper()
	svc, _ := pairedMutateService(t)
	raw := scanManagementInit("complete", 100)
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { return raw, nil })
	return svc, &raw
}
func scanReviewToken(t *testing.T, svc *Service) string {
	t.Helper()
	view, err := svc.GetScanManagement(context.Background())
	if err != nil || len(view.ReviewToken) != 64 || len(view.Devices) != 1 || view.Coverage != "latest_reported_task_only" || view.StopScope != "all_queued_and_scanning_tasks" {
		t.Fatalf("review %+v %v", view, err)
	}
	return view.ReviewToken
}

func TestScanManagementStartExactSingleHostAndSanitizedObservation(t *testing.T) {
	svc, _ := scanManagementService(t)
	token := scanReviewToken(t, svc)
	calls := 0
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		calls++
		if mtype != MTypeCmd || target != "0.0.0.0" || data["item"] != "scheduleWeakPasswordScanTask" || len(data) != 2 {
			t.Fatal("wrong operation")
		}
		value := data["value"].(map[string]any)
		if len(value) != 2 || value["type"] != "host" || value["target"] != "02:00:00:00:00:01" {
			t.Fatalf("widened target %+v", value)
		}
		return json.RawMessage(`{"code":200,"data":{"tasks":{"02:00:00:00:00:01":{"state":"queued","ts":101,"pendingHosts":{"02:00:00:00:00:01":1},"password":"SECRET","results":[{"host":"02:00:00:00:00:01","result":[{"port":22,"username":"SECRET","password":"SECRET"}]}]}}}}`), nil
	})
	req := ScanManagementRequest{Action: "start", Target: "02:00:00:00:00:01", ReviewToken: token}
	result, err := svc.ManageScan(context.Background(), req)
	if err != nil || calls != 1 || !result.Attempted || result.Outcome != "new_matching_task_observed" || result.Scope != "single_host" || result.Snapshot == nil {
		t.Fatalf("result %+v %v", result, err)
	}
	raw, _ := json.Marshal(result)
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "password") {
		t.Fatal("credentials escaped")
	}
	result, err = svc.ManageScan(context.Background(), req)
	if !errors.Is(err, ErrScanManagementConflict) || result.Attempted || calls != 1 {
		t.Fatal("review replay submitted another operation")
	}
}

func TestScanManagementAmbiguousRepliesNeverProveNewTaskOrGlobalStop(t *testing.T) {
	replies := []string{
		`{"code":200,"data":{"tasks":{"02:00:00:00:00:01":{"state":"scanning","ts":100}}}}`,
		`{"code":200,"data":{"tasks":{"02:00:00:00:00:02":{"state":"scanning","ts":101}}}}`,
		`{"code":200,"data":{"tasks":{"02:00:00:00:00:01":{"state":"complete","ts":101}}}}`,
		`{"code":200,"data":{}}`, `{"code":500,"data":{}}`,
	}
	for _, reply := range replies {
		t.Run(reply, func(t *testing.T) {
			svc, _ := scanManagementService(t)
			token := scanReviewToken(t, svc)
			calls := 0
			svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
				calls++
				return json.RawMessage(reply), nil
			})
			result, err := svc.ManageScan(context.Background(), ScanManagementRequest{Action: "start", Target: "02:00:00:00:00:01", ReviewToken: token})
			if !errors.Is(err, ErrScanManagementUncertain) || !result.Attempted || result.Outcome != "uncertain" || calls != 1 {
				t.Fatalf("ambiguous result %+v %v", result, err)
			}
		})
	}
	svc, _ := scanManagementService(t)
	token := scanReviewToken(t, svc)
	svc.SetSendFn(func(_ context.Context, _ Creds, mtype string, data map[string]any, target string) (json.RawMessage, error) {
		if mtype != MTypeCmd || target != "0.0.0.0" || data["item"] != "stopWeakPasswordScanTask" || len(data["value"].(map[string]any)) != 0 {
			t.Fatal("not explicit global stop")
		}
		return json.RawMessage(`{"code":200,"data":{"tasks":{"02:00:00:00:00:01":{"state":"stopped","ts":100,"ets":101}}}}`), nil
	})
	result, err := svc.ManageScan(context.Background(), ScanManagementRequest{Action: "stop_all", ReviewToken: token})
	if !errors.Is(err, ErrScanManagementUncertain) || !result.Attempted || result.Scope != "all_queued_and_scanning_tasks" || result.Outcome != "uncertain" {
		t.Fatalf("latest-only stop overclaimed %+v %v", result, err)
	}
}

func TestScanManagementReviewGuardsAndNoAutomaticRetry(t *testing.T) {
	for _, kind := range []string{"expired", "stale", "active", "unknown_host", "pair_changed", "transport"} {
		t.Run(kind, func(t *testing.T) {
			svc, raw := scanManagementService(t)
			token := scanReviewToken(t, svc)
			req := ScanManagementRequest{Action: "start", Target: "02:00:00:00:00:01", ReviewToken: token}
			calls := 0
			svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
				calls++
				return nil, errors.New("SECRET transport error")
			})
			switch kind {
			case "expired":
				review := svc.scanManagement.reviews[token]
				review.expires = time.Now().Add(-time.Second)
				svc.scanManagement.reviews[token] = review
			case "stale":
				*raw = scanManagementInit("complete", 101)
			case "active":
				*raw = scanManagementInit("scanning", 100)
			case "unknown_host":
				req.Target = "02:00:00:00:00:02"
			case "pair_changed":
				svc.mu.Lock()
				svc.pairGeneration++
				svc.mu.Unlock()
			}
			result, err := svc.ManageScan(context.Background(), req)
			if kind == "transport" {
				if !errors.Is(err, ErrScanManagementUncertain) || !result.Attempted || calls != 1 || result.Snapshot != nil {
					t.Fatalf("transport %+v %v", result, err)
				}
			} else if err == nil || result.Attempted || calls != 0 {
				t.Fatalf("guard failed %+v %v calls%d", result, err, calls)
			}
			encoded, _ := json.Marshal(result)
			if strings.Contains(string(encoded), "SECRET") {
				t.Fatal("raw error leaked")
			}
			_, _ = svc.ManageScan(context.Background(), req)
			if kind == "transport" && calls != 1 {
				t.Fatal("ambiguous command retried")
			}
		})
	}
}

func TestScanManagementConcurrentReviewsSubmitOnlyOnce(t *testing.T) {
	svc, _ := scanManagementService(t)
	a := scanReviewToken(t, svc)
	b := scanReviewToken(t, svc)
	var calls atomic.Int32
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		calls.Add(1)
		return nil, errors.New("ambiguous")
	})
	var wg sync.WaitGroup
	for _, token := range []string{a, b} {
		wg.Add(1)
		go func(token string) {
			defer wg.Done()
			_, _ = svc.ManageScan(context.Background(), ScanManagementRequest{Action: "start", Target: "02:00:00:00:00:01", ReviewToken: token})
		}(token)
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("concurrent commands %d", calls.Load())
	}
}

func TestScanManagementPreflightUsesInitOnlyAndRejectsMalformedSource(t *testing.T) {
	svc, _ := scanManagementService(t)
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("read used mutating tasks getter")
		return nil, nil
	})
	for _, raw := range []string{`{}`, `{"hosts":null,"weakPasswordScanResult":{"tasks":{}}}`, `{"hosts":[],"weakPasswordScanResult":{"tasks":{"opaque":{"state":"future","ts":100}}}}`, `{"hosts":[{"mac":"02:00:00:00:00:01"},{"mac":"02:00:00:00:00:01"}],"weakPasswordScanResult":{"tasks":{}}}`} {
		svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { return json.RawMessage(raw), nil })
		if _, err := svc.GetScanManagement(context.Background()); err == nil {
			t.Fatalf("malformed source accepted %s", raw)
		}
	}
}

func TestScanManagementPostCommandPairingChangeDiscardsReply(t *testing.T) {
	svc, _ := scanManagementService(t)
	token := scanReviewToken(t, svc)
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		// ManageScan releases svc.mu before invoking the transport; simulate a
		// concurrent credential generation change under svc.mu.
		svc.mu.Lock()
		svc.pairGeneration++
		svc.mu.Unlock()
		return json.RawMessage(`{"code":200,"data":{"tasks":{"02:00:00:00:00:01":{"state":"queued","ts":101}}}}`), nil
	})
	result, err := svc.ManageScan(context.Background(), ScanManagementRequest{Action: "start", Target: "02:00:00:00:00:01", ReviewToken: token})
	if !errors.Is(err, ErrNotPaired) || !result.Attempted || result.Snapshot != nil || result.Outcome != "uncertain" {
		t.Fatalf("old pairing reply escaped %+v %v", result, err)
	}
}

func TestScanManagementSendDoesNotBlockStatus(t *testing.T) {
	svc, _ := scanManagementService(t)
	token := scanReviewToken(t, svc)
	inSend := make(chan struct{})
	release := make(chan struct{})
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		close(inSend)
		<-release
		return json.RawMessage(`{"code":200,"data":{"tasks":{"02:00:00:00:00:01":{"state":"queued","ts":101}}}}`), nil
	})
	done := make(chan error, 1)
	go func() {
		_, err := svc.ManageScan(context.Background(), ScanManagementRequest{Action: "start", Target: "02:00:00:00:00:01", ReviewToken: token})
		done <- err
	}()
	<-inSend
	statusDone := make(chan Status, 1)
	go func() {
		statusDone <- svc.Status()
	}()
	select {
	case st := <-statusDone:
		if !st.Paired {
			t.Fatalf("expected paired status while ManageScan send in flight: %+v", st)
		}
	case <-time.After(500 * time.Millisecond):
		close(release)
		t.Fatal("Status() blocked while ManageScan LAN send was in flight")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("ManageScan: %v", err)
	}
}

func TestScanManagementAlreadyActiveReviewCannotStart(t *testing.T) {
	svc, raw := scanManagementService(t)
	*raw = scanManagementInit("queued", 100)
	token := scanReviewToken(t, svc)
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("started over observed active task")
		return nil, nil
	})
	result, err := svc.ManageScan(context.Background(), ScanManagementRequest{Action: "start", Target: "02:00:00:00:00:01", ReviewToken: token})
	if !errors.Is(err, ErrScanManagementConflict) || result.Attempted {
		t.Fatalf("active task guard %+v %v", result, err)
	}
}

func TestScanManagementFirstScanMissingStoredResultIsUnknownNotIdle(t *testing.T) {
	for _, suffix := range []string{"", `,"weakPasswordScanResult":{}`, `,"weakPasswordScanResult":{"tasks":{}}`} {
		t.Run(suffix, func(t *testing.T) {
			svc, _ := scanManagementService(t)
			source := json.RawMessage(`{"hosts":[{"mac":"02:00:00:00:00:01","name":"Synthetic device"}]` + suffix + `}`)
			svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { return source, nil })
			token := scanReviewToken(t, svc)
			calls := 0
			svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
				calls++
				return json.RawMessage(`{"code":200,"data":{"tasks":{"02:00:00:00:00:01":{"ts":101,"state":"queued"}}}}`), nil
			})
			result, err := svc.ManageScan(context.Background(), ScanManagementRequest{Action: "start", Target: "02:00:00:00:00:01", ReviewToken: token})
			if err != nil || !result.Attempted || result.Outcome != "new_matching_task_observed" || calls != 1 {
				t.Fatalf("first scan %+v %v", result, err)
			}
		})
	}
}

func TestScanManagementFirstScanAppearanceInvalidatesReview(t *testing.T) {
	svc, _ := scanManagementService(t)
	source := json.RawMessage(`{"hosts":[{"mac":"02:00:00:00:00:01"}]}`)
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { return source, nil })
	token := scanReviewToken(t, svc)
	source = json.RawMessage(`{"hosts":[{"mac":"02:00:00:00:00:01"}],"weakPasswordScanResult":{"tasks":{}}}`)
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("source appearance did not invalidate review")
		return nil, nil
	})
	result, err := svc.ManageScan(context.Background(), ScanManagementRequest{Action: "start", Target: "02:00:00:00:00:01", ReviewToken: token})
	if !errors.Is(err, ErrScanManagementConflict) || result.Attempted {
		t.Fatalf("absent result sentinel %+v %v", result, err)
	}
	for _, bad := range []string{`null`, `{"tasks":null}`, `{"tasks":[]}`} {
		source = json.RawMessage(`{"hosts":[{"mac":"02:00:00:00:00:01"}],"weakPasswordScanResult":` + bad + `}`)
		if _, err := svc.GetScanManagement(context.Background()); !errors.Is(err, ErrScanManagementUnavailable) {
			t.Fatalf("malformed present result %s accepted: %v", bad, err)
		}
	}
}

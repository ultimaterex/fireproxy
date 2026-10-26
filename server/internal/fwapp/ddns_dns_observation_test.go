package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func ddnsDNSService(t *testing.T) *Service {
	t.Helper()
	svc, _ := pairedMutateService(t)
	svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
		return json.RawMessage(`{"ddns":"Synthetic.Example.Test.","password":"SECRET"}`), nil
	})
	svc.SetSendFn(func(context.Context, Creds, string, map[string]any, string) (json.RawMessage, error) {
		t.Fatal("DNS observation sent router command")
		return nil, nil
	})
	return svc
}

func TestDDNSDNSObservationConfiguredAbsoluteNameAndFamilies(t *testing.T) {
	svc := ddnsDNSService(t)
	calls := []string{}
	svc.SetDDNSLookupIP(func(ctx context.Context, network, hostname string) ([]net.IP, error) {
		calls = append(calls, network)
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > ddnsDNSFamilyTimeout || hostname != "synthetic.example.test." {
			t.Fatalf("unbounded/search-relative lookup %s %s", network, hostname)
		}
		if network == "ip4" {
			return []net.IP{net.ParseIP("192.0.2.2"), net.ParseIP("192.0.2.1"), net.ParseIP("192.0.2.2")}, nil
		}
		if network != "ip6" {
			t.Fatal("unexpected family")
		}
		return []net.IP{net.ParseIP("2001:db8::2"), net.ParseIP("2001:db8::1")}, nil
	})
	view, err := svc.GetDDNSDNSObservation(context.Background())
	if err != nil || len(calls) != 2 || view.Hostname != "synthetic.example.test" || view.Resolver != "fireproxy_server_system_resolver" || view.Coverage != "server_resolver_answer_observation" || view.A.Status != "answers" || len(view.A.Addresses) != 2 || view.A.Addresses[0] != "192.0.2.1" || view.AAAA.Addresses[0] != "2001:db8::1" || view.A.ObservedAt == "" || view.AAAA.ObservedAt == "" || view.HostnameReadAt == "" || view.HostnameRecheckedAt == "" || len(view.Limitations) != 3 {
		t.Fatalf("view %+v %v", view, err)
	}
	encoded, _ := json.Marshal(view)
	if strings.Contains(string(encoded), "SECRET") || strings.Contains(string(encoded), "published_address") {
		t.Fatal("secret or publication claim escaped")
	}
}

func TestDDNSDNSFamilyLimitsAndInvalidAddresses(t *testing.T) {
	ips := []net.IP{nil, net.ParseIP("2001:db8::1")}
	for i := 1; i <= 20; i++ {
		ips = append(ips, net.ParseIP(fmt.Sprintf("192.0.2.%d", i)))
	}
	result := observeDDNSDNSFamily(context.Background(), func(context.Context, string, string) ([]net.IP, error) { return ips, nil }, "ip4", "synthetic.example.test")
	if result.Status != "answers" || len(result.Addresses) != 16 || result.Omitted != 4 || result.Invalid != 2 {
		t.Fatalf("bound %+v", result)
	}
	result = observeDDNSDNSFamily(context.Background(), func(context.Context, string, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("192.0.2.1")}, nil
	}, "ip6", "synthetic.example.test")
	if result.Status != "failed" || len(result.Addresses) != 0 || result.Invalid != 1 {
		t.Fatalf("wrong family accepted %+v", result)
	}
}

func TestDDNSDNSObservationFamilyFailuresAreIndependentAndSanitized(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status string
	}{
		{&net.DNSError{Err: "SECRET", Name: "SECRET", Server: "SECRET", IsNotFound: true}, "no_records_or_name"},
		{&net.DNSError{Err: "SECRET", IsTimeout: true}, "timeout"},
		{context.DeadlineExceeded, "timeout"}, {context.Canceled, "failed"}, {errors.New("SECRET"), "failed"}, {nil, "no_records_or_name"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			svc := ddnsDNSService(t)
			svc.SetDDNSLookupIP(func(_ context.Context, network, _ string) ([]net.IP, error) {
				if network == "ip4" {
					return nil, tc.err
				}
				return []net.IP{net.ParseIP("2001:db8::1")}, nil
			})
			view, err := svc.GetDDNSDNSObservation(context.Background())
			if err != nil || view.A.Status != tc.status || len(view.A.Addresses) != 0 || view.AAAA.Status != "answers" {
				t.Fatalf("per-family %+v %v", view, err)
			}
			encoded, _ := json.Marshal(view)
			if strings.Contains(string(encoded), "SECRET") {
				t.Fatal("raw resolver error leaked")
			}
		})
	}
}

func TestDDNSDNSObservationChangedHostnameAndPairingDiscardAnswers(t *testing.T) {
	for _, pairChange := range []bool{false, true} {
		t.Run(fmt.Sprint(pairChange), func(t *testing.T) {
			svc := ddnsDNSService(t)
			reads := 0
			svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) {
				reads++
				name := "synthetic.example.test"
				if reads > 1 {
					if pairChange {
						svc.mu.Lock()
						svc.pairGeneration++
						svc.mu.Unlock()
					} else {
						name = "changed.example.test"
					}
				}
				return json.RawMessage(fmt.Sprintf(`{"ddns":%q}`, name)), nil
			})
			svc.SetDDNSLookupIP(func(context.Context, string, string) ([]net.IP, error) {
				return []net.IP{net.ParseIP("192.0.2.1")}, nil
			})
			view, err := svc.GetDDNSDNSObservation(context.Background())
			want := ErrDDNSDNSObservationChanged
			if pairChange {
				want = ErrNotPaired
			}
			if !errors.Is(err, want) || view.Hostname != "" || len(view.A.Addresses) != 0 || len(view.AAAA.Addresses) != 0 {
				t.Fatalf("stale identity answers %+v %v", view, err)
			}
		})
	}
}

func TestDDNSDNSObservationNeverLooksUpArbitraryOrMissingName(t *testing.T) {
	for _, raw := range []string{`{}`, `{"ddns":null}`, `{"ddns":"http://example.test"}`, `{"ddns":"192.0.2.1"}`, `{"ddns":"*.example.test"}`, `{"ddns":"name"}`} {
		svc := ddnsDNSService(t)
		svc.SetFetchInit(func(context.Context, Creds) (json.RawMessage, error) { return json.RawMessage(raw), nil })
		svc.SetDDNSLookupIP(func(context.Context, string, string) ([]net.IP, error) {
			t.Fatal("unreported/invalid hostname lookup")
			return nil, nil
		})
		if _, err := svc.GetDDNSDNSObservation(context.Background()); err == nil {
			t.Fatalf("invalid reported hostname %s", raw)
		}
	}
}

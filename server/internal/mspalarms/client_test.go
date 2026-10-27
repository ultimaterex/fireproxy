package mspalarms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testGID = "12345678-1234-1234-1234-123456789abc"

var testNow = time.Unix(1800000000, 0)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func testClient(t *testing.T, f roundTrip) *Client {
	t.Helper()
	p := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(p, []byte("synthetic-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c, e := New("https://synthetic.invalid", p)
	if e != nil {
		t.Fatal(e)
	}
	c.http.Transport = f
	return c
}
func response(body string, status int) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}
func row(id int) string {
	return fmt.Sprintf(`{"aid":%d,"type":1,"ts":1799999999,"gid":%q,"message":"synthetic","device":{"id":"aa:bb:cc:dd:ee:ff","ip":"192.0.2.1","name":"test"},"secret":"never exported"}`, id, testGID)
}
func TestCapturePaginationAndDeduplication(t *testing.T) {
	calls := 0
	c := testClient(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "GET" || r.URL.Host != "synthetic.invalid" || r.URL.Path != "/v2/alarms" || r.Header.Get("Authorization") != "Token synthetic-token" {
			t.Fatal("request escaped fixed contract")
		}
		q := r.URL.Query()
		if q.Get("query") != fmtQuery(testGID, "active", testNow.Unix()-86400, testNow.Unix()) || q.Get("limit") != "500" || q.Get("sortBy") != "ts:desc" {
			t.Fatalf("query %v", q)
		}
		if calls == 1 {
			return response(`{"count":1,"results":[`+row(1)+`],"next_cursor":"opaque+cursor"}`, 200), nil
		}
		if q.Get("cursor") != "opaque+cursor" {
			t.Fatal("cursor changed")
		}
		return response(`{"count":2,"results":[`+row(1)+`,`+row(2)+`]}`, 200), nil
	})
	out, e := c.Capture(context.Background(), testGID, "24h", "active", testNow)
	if e != nil || out.Validate("24h", "active") != nil || !out.TraversalComplete || len(out.Alarms) != 2 || out.DuplicateRows != 1 || calls != 2 {
		t.Fatalf("%+v %v", out, e)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "secret") || strings.Contains(string(raw), testGID) || strings.Contains(string(raw), "synthetic-token") {
		t.Fatal("private source data exported")
	}
	if out.Alarms[0].ReportedStatus != nil {
		t.Fatal("invented status")
	}
}
func TestCaptureRejectsMalformedAndScope(t *testing.T) {
	cases := map[string]string{"count": `{"count":2,"results":[]}`, "null": `{"count":0,"results":null}`, "duplicate-key": `{"count":0,"count":0,"results":[]}`, "status": `{"count":1,"results":[` + strings.Replace(row(1), `"aid":1`, `"status":2,"aid":1`, 1) + `]}`, "box": `{"count":1,"results":[` + strings.Replace(row(1), testGID, "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", 1) + `]}`, "interval": `{"count":1,"results":[` + strings.Replace(row(1), "1799999999", "1800000000", 1) + `]}`, "cursor": `{"count":0,"results":[],"next_cursor":false}`}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			c := testClient(t, func(*http.Request) (*http.Response, error) { return response(body, 200), nil })
			out, e := c.Capture(context.Background(), testGID, "24h", "active", testNow)
			if !errors.Is(e, ErrUnavailable) || out.TraversalComplete || out.Validate("24h", "active") != nil {
				t.Fatalf("%+v %v", out, e)
			}
		})
	}
}
func TestCaptureFailuresAndPartial(t *testing.T) {
	for status, reason := range map[int]string{401: "source-auth-denied", 403: "source-auth-denied", 429: "source-rate-limited", 302: "source-redirect-denied", 500: "source-unavailable"} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := 0
			c := testClient(t, func(*http.Request) (*http.Response, error) {
				calls++
				return response("sensitive upstream body", status), nil
			})
			out, e := c.Capture(context.Background(), testGID, "7d", "archived", testNow)
			if !errors.Is(e, ErrUnavailable) || out.FailureReason != reason || calls != 1 || out.Validate("7d", "archived") != nil {
				t.Fatalf("%+v %v", out, e)
			}
		})
	}
	for _, mode := range []string{"conflict", "loop", "pages", "bytes"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			c := testClient(t, func(*http.Request) (*http.Response, error) {
				calls++
				switch mode {
				case "bytes":
					return response(strings.Repeat("x", MaxPageBytes+1), 200), nil
				case "pages":
					return response(fmt.Sprintf(`{"count":0,"results":[],"next_cursor":"%d"}`, calls), 200), nil
				case "loop":
					return response(`{"count":1,"results":[`+row(1)+`],"next_cursor":"same"}`, 200), nil
				default:
					if calls == 1 {
						return response(`{"count":1,"results":[`+row(1)+`],"next_cursor":"next"}`, 200), nil
					}
					return response(`{"count":1,"results":[`+strings.Replace(row(1), "synthetic", "changed", 1)+`]}`, 200), nil
				}
			})
			out, e := c.Capture(context.Background(), testGID, "24h", "active", testNow)
			if e == nil || out.TraversalComplete || out.Validate("24h", "active") != nil {
				t.Fatalf("%+v %v", out, e)
			}
			if mode == "pages" && calls != MaxPages {
				t.Fatal(calls)
			}
			if (mode == "loop" || mode == "conflict") && len(out.Alarms) != 1 {
				t.Fatal("lost labelled partial")
			}
		})
	}
}
func TestConfigurationAndTokenFailClosed(t *testing.T) {
	for _, origin := range []string{"http://test.invalid", "https://u:p@test.invalid", "https://test.invalid/path", "https://test.invalid?x=1", "https://test.invalid#"} {
		if _, e := New(origin, "unused"); !errors.Is(e, ErrInvalid) {
			t.Fatal(origin, e)
		}
	}
	if c, e := New("", ""); c != nil || e != nil {
		t.Fatal("disabled config")
	}
	for _, value := range []string{"", "space token", strings.Repeat("x", 8193)} {
		c := testClient(t, func(*http.Request) (*http.Response, error) {
			t.Fatal("invalid token requested network")
			return nil, nil
		})
		os.WriteFile(c.tokenFile, []byte(value), 0600)
		out, e := c.Capture(context.Background(), testGID, "24h", "active", testNow)
		if e == nil || out.FailureReason != "configuration-unavailable" {
			t.Fatal(out, e)
		}
	}
	if _, e := readToken(t.TempDir()); e == nil {
		t.Fatal("directory accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := testClient(t, func(*http.Request) (*http.Response, error) { t.Fatal("cancelled request sent"); return nil, nil })
	out, e := c.Capture(ctx, testGID, "24h", "active", testNow)
	if e == nil || out.FailureReason != "source-timeout" {
		t.Fatal(out, e)
	}
}
func TestCaptureFullPageWithEqualTimestamps(t *testing.T) {
	calls := 0
	c := testClient(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			rows := make([]string, 500)
			for i := range rows {
				rows[i] = row(i + 1)
			}
			return response(`{"count":500,"results":[`+strings.Join(rows, ",")+`],"next_cursor":"next"}`, 200), nil
		}
		return response(`{"count":1,"results":[`+row(501)+`],"next_cursor":null}`, 200), nil
	})
	out, e := c.Capture(context.Background(), testGID, "30d", "active", testNow)
	if e != nil || len(out.Alarms) != 501 || out.SourceRows != 501 || out.Pages != 2 || out.Validate("30d", "active") != nil {
		t.Fatal(len(out.Alarms), out, e)
	}
}
func TestRedirectDoesNotForwardAuthorization(t *testing.T) {
	calls := 0
	c := testClient(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "synthetic.invalid" {
			t.Fatal("credential forwarded")
		}
		out := response("", 302)
		out.Header.Set("Location", "https://other.invalid/steal")
		return out, nil
	})
	out, e := c.Capture(context.Background(), testGID, "24h", "active", testNow)
	if e == nil || calls != 1 || out.FailureReason != "source-redirect-denied" {
		t.Fatal(out, e, calls)
	}
}
func TestTypedCaptureValidationRejectsForgedMetadata(t *testing.T) {
	c := testClient(t, func(*http.Request) (*http.Response, error) { return response(`{"count":0,"results":[]}`, 200), nil })
	out, e := c.Capture(context.Background(), testGID, "24h", "active", testNow)
	if e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*Capture){func(c *Capture) { c.End = 253402300800; c.Begin = c.End - 86400 }, func(c *Capture) { c.SourceRows = 1 }, func(c *Capture) { c.FailureReason = "secret" }, func(c *Capture) { c.TraversalComplete = false }, func(c *Capture) { c.Pages = 0 }, func(c *Capture) { c.ReadAt = "invalid" }} {
		bad := out
		change(&bad)
		if bad.Validate("24h", "active") == nil {
			t.Fatalf("forged capture accepted: %+v", bad)
		}
	}
}

// Package mspalarms implements one optional, bounded, read-only MSP alarm query.
// Cursor exhaustion is not an immutable snapshot or a historical retention proof.
package mspalarms

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxRecords    = 10000
	MaxPages      = 20
	PageLimit     = 500
	MaxPageBytes  = 2 * 1024 * 1024
	MaxTotalBytes = 16 * 1024 * 1024
	Source        = "msp_paginated_alarms"
	Coverage      = "cursor_traversal_only"
)

var (
	ErrUnconfigured = errors.New("MSP alarm provider is not configured")
	ErrInvalid      = errors.New("invalid MSP alarm configuration or query")
	ErrUnavailable  = errors.New("MSP alarm capture unavailable")
	uuid            = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
)

type Reader interface {
	Capture(context.Context, string, string, string, time.Time) (Capture, error)
}
type Alarm struct {
	AID            int64   `json:"aid"`
	TypeCode       int64   `json:"type_code"`
	Message        string  `json:"message"`
	Timestamp      float64 `json:"timestamp"`
	ReportedStatus *int    `json:"reported_status,omitempty"`
	DeviceMAC      string  `json:"device_mac,omitempty"`
	DeviceIP       string  `json:"device_ip,omitempty"`
	DeviceName     string  `json:"device_name,omitempty"`
}
type Capture struct {
	Source            string  `json:"source"`
	Coverage          string  `json:"coverage"`
	Period            string  `json:"period"`
	State             string  `json:"state"`
	Begin             int64   `json:"begin"`
	End               int64   `json:"end"`
	Alarms            []Alarm `json:"alarms"`
	Pages             int     `json:"pages"`
	SourceRows        int     `json:"source_rows"`
	DuplicateRows     int     `json:"duplicate_rows"`
	TraversalComplete bool    `json:"traversal_complete"`
	FailureReason     string  `json:"failure_reason,omitempty"`
	StartedAt         string  `json:"started_at"`
	ReadAt            string  `json:"read_at"`
	MaxRecords        int     `json:"max_records"`
	MaxPages          int     `json:"max_pages"`
}
type Client struct {
	base      *url.URL
	tokenFile string
	http      *http.Client
}

func New(baseURL, tokenFile string) (*Client, error) {
	if baseURL == "" && tokenFile == "" {
		return nil, nil
	}
	base, err := url.Parse(baseURL)
	if err != nil || base.Scheme != "https" || base.Host == "" || base.Hostname() == "" || base.User != nil || base.RawQuery != "" || base.ForceQuery || strings.Contains(baseURL, "#") || base.Opaque != "" || base.RawPath != "" || base.Path != "" && base.Path != "/" || tokenFile == "" || len(tokenFile) > 4096 || strings.ContainsAny(tokenFile, "\r\n\x00") {
		return nil, ErrInvalid
	}
	base.Path = ""
	transport := &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 5 * time.Second, IdleConnTimeout: 30 * time.Second}
	transport.ResponseHeaderTimeout = 8 * time.Second
	transport.MaxResponseHeaderBytes = 64 * 1024
	return &Client{base: base, tokenFile: tokenFile, http: &http.Client{Transport: transport, Timeout: 9 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func periodSeconds(period string) int64 {
	switch period {
	case "24h":
		return 86400
	case "7d":
		return 7 * 86400
	case "30d":
		return 30 * 86400
	}
	return 0
}
func ValidQuery(period, state string) bool {
	return periodSeconds(period) > 0 && (state == "active" || state == "archived")
}
func failureAllowed(reason string) bool {
	switch reason {
	case "configuration-unavailable", "source-auth-denied", "source-rate-limited", "source-timeout", "source-unavailable", "source-redirect-denied", "invalid-response", "scope-mismatch", "duplicate-conflict", "cursor-loop", "page-limit-exceeded", "record-limit-exceeded", "response-limit-exceeded":
		return true
	}
	return false
}
func (c *Client) Capture(parent context.Context, gid, period, state string, now time.Time) (Capture, error) {
	if c == nil {
		return Capture{}, ErrUnconfigured
	}
	if !ValidQuery(period, state) || !uuid.MatchString(gid) || now.Unix() <= periodSeconds(period) {
		return Capture{}, ErrInvalid
	}
	out := Capture{Source: Source, Coverage: Coverage, Period: period, State: state, Begin: now.Unix() - periodSeconds(period), End: now.Unix(), Alarms: []Alarm{}, StartedAt: now.UTC().Format(time.RFC3339Nano), MaxRecords: MaxRecords, MaxPages: MaxPages}
	finish := func(reason string) (Capture, error) {
		out.ReadAt = time.Now().UTC().Format(time.RFC3339Nano)
		out.FailureReason = reason
		if reason != "" {
			return out, ErrUnavailable
		}
		out.TraversalComplete = true
		return out, nil
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	if ctx.Err() != nil {
		return finish("source-timeout")
	}
	token, err := readToken(c.tokenFile)
	if err != nil {
		return finish("configuration-unavailable")
	}
	query := fmtQuery(strings.ToLower(gid), state, out.Begin, out.End)
	cursor := ""
	seenCursors := map[string]bool{}
	seenIDs := map[int64][32]byte{}
	totalBytes := 0
	for page := 0; page < MaxPages; page++ {
		if ctx.Err() != nil {
			return finish("source-timeout")
		}
		endpoint := *c.base
		endpoint.Path = "/v2/alarms"
		values := url.Values{"query": []string{query}, "limit": []string{strconv.Itoa(PageLimit)}, "sortBy": []string{"ts:desc"}}
		if cursor != "" {
			values.Set("cursor", cursor)
		}
		endpoint.RawQuery = values.Encode()
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
		if err != nil {
			return finish("invalid-response")
		}
		request.Header.Set("Authorization", "Token "+token)
		request.Header.Set("Accept", "application/json")
		response, err := c.http.Do(request)
		if err != nil {
			var timeout net.Error
			if ctx.Err() != nil || errors.As(err, &timeout) && timeout.Timeout() {
				return finish("source-timeout")
			}
			return finish("source-unavailable")
		}
		if response.StatusCode != 200 {
			_ = response.Body.Close()
			switch {
			case response.StatusCode == 401 || response.StatusCode == 403:
				return finish("source-auth-denied")
			case response.StatusCode == 429:
				return finish("source-rate-limited")
			case response.StatusCode >= 300 && response.StatusCode < 400:
				return finish("source-redirect-denied")
			default:
				return finish("source-unavailable")
			}
		}
		raw, err := io.ReadAll(io.LimitReader(response.Body, MaxPageBytes+1))
		_ = response.Body.Close()
		if err != nil {
			return finish("source-unavailable")
		}
		totalBytes += len(raw)
		if len(raw) > MaxPageBytes || totalBytes > MaxTotalBytes {
			return finish("response-limit-exceeded")
		}
		if _, ok := strictObject(raw); !ok {
			return finish("invalid-response")
		}
		var body struct {
			Count   *int              `json:"count"`
			Results []json.RawMessage `json:"results"`
			Next    json.RawMessage   `json:"next_cursor"`
		}
		decoder := json.NewDecoder(strings.NewReader(string(raw)))
		if decoder.Decode(&body) != nil || body.Count == nil || body.Results == nil || *body.Count != len(body.Results) || len(body.Results) > PageLimit {
			return finish("invalid-response")
		}
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			return finish("invalid-response")
		}
		out.Pages++
		for _, record := range body.Results {
			alarm, canonical, reason := parseAlarm(record, gid, state, out.Begin, out.End)
			if reason != "" {
				return finish(reason)
			}
			hash := sha256.Sum256(canonical)
			if previous, exists := seenIDs[alarm.AID]; exists {
				if previous != hash {
					return finish("duplicate-conflict")
				}
				out.SourceRows++
				out.DuplicateRows++
				continue
			}
			if len(out.Alarms) >= MaxRecords {
				return finish("record-limit-exceeded")
			}
			seenIDs[alarm.AID] = hash
			out.SourceRows++
			out.Alarms = append(out.Alarms, alarm)
		}
		if len(body.Next) == 0 || string(body.Next) == "null" {
			return finish("")
		}
		var next string
		if json.Unmarshal(body.Next, &next) != nil || next == "" || len(next) > 4096 || !visible(next) {
			return finish("invalid-response")
		}
		if seenCursors[next] {
			return finish("cursor-loop")
		}
		seenCursors[next] = true
		cursor = next
	}
	return finish("page-limit-exceeded")
}
func fmtQuery(gid, state string, begin, end int64) string {
	return "box.id:" + gid + " status:" + state + " ts:>=" + strconv.FormatInt(begin, 10) + " ts:<" + strconv.FormatInt(end, 10)
}
func readToken(path string) (string, error) {
	// Reject nonregular paths before opening: opening a FIFO/device may block.
	pre, err := os.Lstat(path)
	if err != nil || !pre.Mode().IsRegular() || pre.Size() > 8192 {
		return "", ErrUnavailable
	}
	file, err := os.Open(path)
	if err != nil {
		return "", ErrUnavailable
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8192 {
		return "", ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(file, 8193))
	if err != nil || len(raw) > 8192 {
		return "", ErrUnavailable
	}
	token := strings.TrimSpace(string(raw))
	if len(token) < 1 || len(token) > 4096 || !visible(token) {
		return "", ErrUnavailable
	}
	return token, nil
}
func visible(text string) bool {
	for _, r := range text {
		if r < 33 || r > 126 {
			return false
		}
	}
	return true
}
func parseAlarm(raw json.RawMessage, gid, state string, begin, end int64) (Alarm, []byte, string) {
	fields, valid := strictObject(raw)
	if !valid {
		return Alarm{}, nil, "invalid-response"
	}
	var sourceGID string
	if json.Unmarshal(fields["gid"], &sourceGID) != nil || !uuid.MatchString(sourceGID) || !strings.EqualFold(gid, sourceGID) {
		return Alarm{}, nil, "scope-mismatch"
	}
	number := func(key string) (float64, bool) {
		var value *float64
		if json.Unmarshal(fields[key], &value) != nil || value == nil || math.IsNaN(*value) || math.IsInf(*value, 0) {
			return 0, false
		}
		return *value, true
	}
	aid, ok := number("aid")
	if !ok || aid < 1 || aid > 9007199254740991 || math.Trunc(aid) != aid {
		return Alarm{}, nil, "invalid-response"
	}
	kind, ok := number("type")
	if !ok || kind < 1 || kind > 9007199254740991 || math.Trunc(kind) != kind {
		return Alarm{}, nil, "invalid-response"
	}
	stamp, ok := number("ts")
	if !ok || stamp < float64(begin) || stamp >= float64(end) {
		return Alarm{}, nil, "scope-mismatch"
	}
	alarm := Alarm{AID: int64(aid), TypeCode: int64(kind), Timestamp: stamp}
	if string(fields["message"]) == "null" || json.Unmarshal(fields["message"], &alarm.Message) != nil || !utf8.ValidString(alarm.Message) || len(alarm.Message) > 4096 {
		return Alarm{}, nil, "invalid-response"
	}
	if value, exists := fields["status"]; exists {
		var code *int
		if json.Unmarshal(value, &code) != nil || code == nil || *code != 1 && *code != 2 {
			return Alarm{}, nil, "invalid-response"
		}
		expected := 1
		if state == "archived" {
			expected = 2
		}
		if *code != expected {
			return Alarm{}, nil, "scope-mismatch"
		}
		alarm.ReportedStatus = code
	}
	if value, exists := fields["device"]; exists && string(value) != "null" {
		if _, ok := strictObject(value); !ok {
			return Alarm{}, nil, "invalid-response"
		}
		var device struct {
			ID   string `json:"id"`
			IP   string `json:"ip"`
			Name string `json:"name"`
		}
		if json.Unmarshal(value, &device) != nil || len(device.Name) > 256 || !utf8.ValidString(device.Name) {
			return Alarm{}, nil, "invalid-response"
		}
		alarm.DeviceName = device.Name
		alarm.DeviceMAC = validMAC(device.ID)
		alarm.DeviceIP = validIP(device.IP)
	}
	var canonical any
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	if decoder.Decode(&canonical) != nil {
		return Alarm{}, nil, "invalid-response"
	}
	encoded, _ := json.Marshal(canonical)
	return alarm, encoded, ""
}
func (c Capture) Validate(period, state string) error {
	if !ValidQuery(period, state) || c.Source != Source || c.Coverage != Coverage || c.Period != period || c.State != state || c.Begin <= 0 || c.End <= c.Begin || c.End > 253402300799 || c.End-c.Begin != periodSeconds(period) || c.MaxPages != MaxPages || c.MaxRecords != MaxRecords || c.Alarms == nil || len(c.Alarms) > MaxRecords || c.Pages < 0 || c.Pages > MaxPages || c.SourceRows < 0 || c.SourceRows > c.Pages*PageLimit || c.DuplicateRows < 0 || c.SourceRows != len(c.Alarms)+c.DuplicateRows {
		return ErrInvalid
	}
	if _, err := time.Parse(time.RFC3339Nano, c.StartedAt); err != nil {
		return ErrInvalid
	}
	if _, err := time.Parse(time.RFC3339Nano, c.ReadAt); err != nil {
		return ErrInvalid
	}
	if c.TraversalComplete {
		if c.FailureReason != "" || c.Pages < 1 {
			return ErrInvalid
		}
	} else if !failureAllowed(c.FailureReason) {
		return ErrInvalid
	}
	seen := map[int64]bool{}
	for _, alarm := range c.Alarms {
		if alarm.AID < 1 || alarm.AID > 9007199254740991 || alarm.TypeCode < 1 || alarm.TypeCode > 9007199254740991 || seen[alarm.AID] || alarm.Timestamp < float64(c.Begin) || alarm.Timestamp >= float64(c.End) || math.IsNaN(alarm.Timestamp) || math.IsInf(alarm.Timestamp, 0) || len(alarm.Message) > 4096 || !utf8.ValidString(alarm.Message) || len(alarm.DeviceName) > 256 || !utf8.ValidString(alarm.DeviceName) || alarm.DeviceMAC != "" && validMAC(alarm.DeviceMAC) != alarm.DeviceMAC || alarm.DeviceIP != "" && validIP(alarm.DeviceIP) != alarm.DeviceIP {
			return ErrInvalid
		}
		seen[alarm.AID] = true
		if alarm.ReportedStatus != nil {
			expected := 1
			if state == "archived" {
				expected = 2
			}
			if *alarm.ReportedStatus != expected {
				return ErrInvalid
			}
		}
	}
	return nil
}
func CanonicalGID(gid string) string {
	if !uuid.MatchString(gid) {
		return ""
	}
	return strings.ToLower(gid)
}

func strictObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, false
	}
	out := map[string]json.RawMessage{}
	for decoder.More() {
		token, err := decoder.Token()
		key, ok := token.(string)
		if err != nil || !ok {
			return nil, false
		}
		if _, exists := out[key]; exists {
			return nil, false
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return nil, false
		}
		out[key] = value
	}
	if token, err = decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, false
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil, false
	}
	return out, true
}

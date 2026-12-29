// Package eventcache provides immutable, generation-bound paging of sanitized
// retained-event captures. Source reads never continue against a live offset.
package eventcache

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fireproxy/pkg/eventread"
	"fireproxy/server/internal/fwapp"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const IdleTTL = 10 * time.Minute
const MaxSessions = 4
const MaxSerializedBytes = 32 * 1024 * 1024

var ErrExpired = errors.New("event snapshot expired or unavailable; capture again")
var ErrSourceChanged = errors.New("agent connection changed; capture events again")
var ErrCursor = errors.New("invalid event snapshot cursor or filter")
var ErrUnavailable = errors.New("event snapshot store unavailable")

type Metadata struct {
	CaptureBinding fwapp.SourceIdentityComparison `json:"capture_binding"`
	ID             string                         `json:"id"`
	Query          eventread.Query                `json:"query"`
	CapturedAt     int64                          `json:"captured_at"`
	ExpiresAt      int64                          `json:"expires_at"`
	ExpiresInMS    int64                          `json:"expires_in_ms"`
	Coverage       string                         `json:"coverage"`
	RetainedCount  int64                          `json:"retained_count"`
	WindowCount    int64                          `json:"window_count"`
	Oldest         float64                        `json:"oldest"`
	Newest         float64                        `json:"newest"`
	RawCount       int                            `json:"raw_count"`
	ExcludedHidden int                            `json:"excluded_hidden"`
	TotalRecords   int                            `json:"total_records"`
}
type KindCount struct {
	Category string `json:"category"`
	Kind     string `json:"kind"`
	Count    int    `json:"count"`
}
type Summary struct {
	Rows  int         `json:"rows"`
	Kinds []KindCount `json:"kinds"`
}
type Page struct {
	Snapshot   Metadata           `json:"snapshot"`
	Filter     string             `json:"filter"`
	Cursor     string             `json:"cursor"`
	Offset     int                `json:"offset"`
	Limit      int                `json:"limit"`
	NextCursor string             `json:"next_cursor,omitempty"`
	Records    []eventread.Record `json:"records"`
	Summary    Summary            `json:"summary"`
}
type All struct {
	Snapshot Metadata           `json:"snapshot"`
	Records  []eventread.Record `json:"records"`
}
type Detail struct {
	Snapshot Metadata         `json:"snapshot"`
	Record   eventread.Record `json:"record"`
}
type session struct {
	binding           fwapp.SourceIdentityComparison
	controllerCurrent func() bool
	id                string
	data              eventread.Snapshot
	generation        uint64
	expires           time.Time
	order             uint64
	bytes             int
}
type Store struct {
	mu       sync.Mutex
	sessions map[string]*session
	bytes    int
	order    uint64
	key      [32]byte
	now      func() time.Time
}

func New() (*Store, error) {
	store := &Store{sessions: map[string]*session{}, now: time.Now}
	if _, err := rand.Read(store.key[:]); err != nil {
		return nil, ErrUnavailable
	}
	return store, nil
}
func (s *Store) Put(snapshot eventread.Snapshot, generation uint64) (string, error) {
	return s.PutBound(snapshot, generation, fwapp.UnknownSourceIdentity("capture-identity-unavailable"), nil)
}
func (s *Store) PutBound(snapshot eventread.Snapshot, generation uint64, binding fwapp.SourceIdentityComparison, controllerCurrent func() bool) (string, error) {
	if !fwapp.ValidCaptureIdentityComparison(binding) || binding.AgentGeneration != 0 && binding.AgentGeneration != generation || binding.State != "unknown" && controllerCurrent == nil {
		return "", ErrUnavailable
	}

	if snapshot.Validate(snapshot.Query) != nil || generation == 0 {
		return "", eventread.ErrMalformed
	}
	// Raw agent identity is never frozen in the server cache or returned.
	snapshot.SourceIdentity = nil
	raw, err := json.Marshal(snapshot)
	if err != nil || len(raw) > eventread.MaxTransportBytes {
		return "", eventread.ErrLimit
	}
	var frozen eventread.Snapshot
	if json.Unmarshal(raw, &frozen) != nil {
		return "", eventread.ErrMalformed
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", ErrUnavailable
	}
	id := hex.EncodeToString(nonce[:])
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanup()
	for len(s.sessions) >= MaxSessions || s.bytes+len(raw) > MaxSerializedBytes {
		var oldest *session
		for _, entry := range s.sessions {
			if oldest == nil || entry.order < oldest.order {
				oldest = entry
			}
		}
		if oldest == nil {
			return "", eventread.ErrLimit
		}
		s.remove(oldest.id)
	}
	s.order++
	s.sessions[id] = &session{binding: binding, controllerCurrent: controllerCurrent, id: id, data: frozen, generation: generation, expires: s.now().Add(IdleTTL), order: s.order, bytes: len(raw)}
	s.bytes += len(raw)
	return id, nil
}
func (s *Store) Page(id string, generation uint64, filter, cursor string, limit int) (Page, error) {
	filter, err := normalizeFilter(filter)
	if err != nil || !validLimit(limit) {
		return Page{}, ErrCursor
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, err := s.lookup(id, generation)
	if err != nil {
		return Page{}, err
	}
	offset, err := s.decodeCursor(id, filter, limit, cursor)
	if err != nil {
		return Page{}, err
	}
	matched := []eventread.Record{}
	for _, row := range entry.data.Records {
		if Match(row, filter) {
			matched = append(matched, row)
		}
	}
	if offset > len(matched) {
		return Page{}, ErrCursor
	}
	end := offset + limit
	if end > len(matched) {
		end = len(matched)
	}
	page := Page{Snapshot: s.metadata(entry), Filter: filter, Cursor: cursor, Offset: offset, Limit: limit, Records: cloneRows(matched[offset:end]), Summary: Summarize(matched)}
	if end < len(matched) {
		page.NextCursor = s.cursor(id, filter, limit, end)
	}
	return page, nil
}
func (s *Store) All(id string, generation uint64) (All, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, err := s.lookup(id, generation)
	if err != nil {
		return All{}, err
	}
	return All{Snapshot: s.metadata(entry), Records: cloneRows(entry.data.Records)}, nil
}
func (s *Store) Detail(id, recordID string, generation uint64) (Detail, error) {
	if !hexID(recordID, 64) {
		return Detail{}, ErrCursor
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, err := s.lookup(id, generation)
	if err != nil {
		return Detail{}, err
	}
	for _, row := range entry.data.Records {
		if row.ID == recordID {
			return Detail{Snapshot: s.metadata(entry), Record: cloneRow(row)}, nil
		}
	}
	return Detail{}, ErrExpired
}
func (s *Store) lookup(id string, generation uint64) (*session, error) {
	if !hexID(id, 32) {
		return nil, ErrCursor
	}
	s.cleanup()
	entry := s.sessions[id]
	if entry == nil {
		return nil, ErrExpired
	}
	if entry.generation != generation || entry.controllerCurrent != nil && !entry.controllerCurrent() {
		s.remove(id)
		return nil, ErrSourceChanged
	}
	s.order++
	entry.order = s.order
	entry.expires = s.now().Add(IdleTTL)
	return entry, nil
}
func (s *Store) cleanup() {
	for id, entry := range s.sessions {
		if !s.now().Before(entry.expires) {
			s.remove(id)
		}
	}
}
func (s *Store) remove(id string) {
	if entry := s.sessions[id]; entry != nil {
		s.bytes -= entry.bytes
		delete(s.sessions, id)
	}
}
func (s *Store) metadata(entry *session) Metadata {
	v := entry.data
	remaining := entry.expires.Sub(s.now()).Milliseconds()
	if remaining < 0 {
		remaining = 0
	}
	return Metadata{CaptureBinding: entry.binding, ID: entry.id, Query: v.Query, CapturedAt: v.CapturedAt, ExpiresAt: entry.expires.UnixMilli(), ExpiresInMS: remaining, Coverage: v.Coverage, RetainedCount: v.RetainedCount, WindowCount: v.WindowCount, Oldest: v.Oldest, Newest: v.Newest, RawCount: v.RawCount, ExcludedHidden: v.ExcludedHidden, TotalRecords: len(v.Records)}
}
func (s *Store) cursor(id, filter string, limit, offset int) string {
	payload := fmt.Sprintf("%s\x00%s\x00%d\x00%d", id, filter, limit, offset)
	mac := hmac.New(sha256.New, s.key[:])
	_, _ = mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset) + ":" + hex.EncodeToString(mac.Sum(nil))))
}
func (s *Store) decodeCursor(id, filter string, limit int, cursor string) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	if len(cursor) > 128 {
		return 0, ErrCursor
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, ErrCursor
	}
	parts := strings.Split(string(raw), ":")
	if len(parts) != 2 {
		return 0, ErrCursor
	}
	offset, err := strconv.Atoi(parts[0])
	if err != nil || offset < 0 || offset > eventread.MaxRecords || !hmac.Equal([]byte(cursor), []byte(s.cursor(id, filter, limit, offset))) {
		return 0, ErrCursor
	}
	return offset, nil
}
func normalizeFilter(value string) (string, error) {
	if len(value) > 1024 || !utf8.ValidString(value) || strings.IndexFunc(value, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
		return "", ErrCursor
	}
	return strings.ToLower(strings.TrimSpace(value)), nil
}
func validLimit(value int) bool { return value == 10 || value == 25 || value == 50 || value == 100 }
func hexID(value string, size int) bool {
	if len(value) != size || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
func Match(row eventread.Record, filter string) bool {
	if filter == "" {
		return true
	}
	for _, value := range []string{row.Category, row.Kind, row.Target, row.Actor} {
		if strings.Contains(strings.ToLower(value), filter) {
			return true
		}
	}
	return false
}
func Summarize(rows []eventread.Record) Summary {
	summary := Summary{Rows: len(rows), Kinds: []KindCount{}}
	counts := map[[2]string]int{}
	for _, row := range rows {
		counts[[2]string{row.Category, row.Kind}]++
	}
	for key, count := range counts {
		summary.Kinds = append(summary.Kinds, KindCount{Category: key[0], Kind: key[1], Count: count})
	}
	sort.Slice(summary.Kinds, func(i, j int) bool {
		a, b := summary.Kinds[i], summary.Kinds[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		return a.Kind < b.Kind
	})
	return summary
}
func cloneNumber(value *float64) *float64 {
	if value == nil {
		return nil
	}
	v := *value
	return &v
}
func cloneRow(row eventread.Record) eventread.Record {
	row.ReportedTimestamp = cloneNumber(row.ReportedTimestamp)
	row.Value = cloneNumber(row.Value)
	row.Previous = cloneNumber(row.Previous)
	if row.Success != nil {
		value := *row.Success
		row.Success = &value
	}
	return row
}
func cloneRows(rows []eventread.Record) []eventread.Record {
	out := make([]eventread.Record, 0, len(rows))
	for _, row := range rows {
		out = append(out, cloneRow(row))
	}
	return out
}

// Package flowcache freezes typed agent observations for stable filtered paging.
package flowcache

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fireproxy/pkg/flowread"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	IdleTTL            = 10 * time.Minute
	MaxSessions        = 4
	MaxSerializedBytes = 32 * 1024 * 1024
)

var (
	ErrExpired       = errors.New("snapshot expired or unavailable; capture a new snapshot")
	ErrSourceChanged = errors.New("agent connection changed; capture a new snapshot")
	ErrCursor        = errors.New("invalid snapshot cursor or filter")
	ErrUnavailable   = errors.New("snapshot store unavailable")
)

type Metadata struct {
	ID           string                  `json:"id"`
	Query        flowread.Query          `json:"query"`
	CapturedAt   int64                   `json:"captured_at"`
	ExpiresAt    int64                   `json:"expires_at"`
	ExpiresInMS  int64                   `json:"expires_in_ms"`
	Coverage     string                  `json:"coverage"`
	Feeds        []flowread.FeedCoverage `json:"feeds"`
	RawCount     int                     `json:"raw_count"`
	TotalRecords int                     `json:"total_records"`
}
type Bucket struct {
	Timestamp        int64    `json:"timestamp"`
	Count            int      `json:"count"`
	Upload           *float64 `json:"upload,omitempty"`
	Download         *float64 `json:"download,omitempty"`
	UploadRows       int      `json:"upload_rows"`
	DownloadRows     int      `json:"download_rows"`
	UploadOverflow   bool     `json:"upload_overflow,omitempty"`
	DownloadOverflow bool     `json:"download_overflow,omitempty"`
}
type Summary struct {
	Rows             int      `json:"rows"`
	Blocked          int      `json:"blocked"`
	BlockedPercent   *float64 `json:"blocked_percent,omitempty"`
	Upload           *float64 `json:"upload,omitempty"`
	Download         *float64 `json:"download,omitempty"`
	UploadRows       int      `json:"upload_rows"`
	DownloadRows     int      `json:"download_rows"`
	UploadOverflow   bool     `json:"upload_overflow,omitempty"`
	DownloadOverflow bool     `json:"download_overflow,omitempty"`
	Histogram        []Bucket `json:"histogram"`
}
type Page struct {
	Snapshot   Metadata          `json:"snapshot"`
	Filter     string            `json:"filter"`
	Cursor     string            `json:"cursor"`
	Offset     int               `json:"offset"`
	Limit      int               `json:"limit"`
	NextCursor string            `json:"next_cursor,omitempty"`
	Records    []flowread.Record `json:"records"`
	Summary    Summary           `json:"summary"`
}
type All struct {
	Snapshot Metadata          `json:"snapshot"`
	Records  []flowread.Record `json:"records"`
}
type Detail struct {
	Snapshot Metadata        `json:"snapshot"`
	Record   flowread.Record `json:"record"`
}
type session struct {
	id         string
	data       flowread.Snapshot
	generation uint64
	expires    time.Time
	order      uint64
	bytes      int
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
	s := &Store{sessions: map[string]*session{}, now: time.Now}
	if _, err := rand.Read(s.key[:]); err != nil {
		return nil, ErrUnavailable
	}
	return s, nil
}
func (s *Store) Put(snapshot flowread.Snapshot, generation uint64) (string, error) {
	if snapshot.Validate(snapshot.Query) != nil || generation == 0 {
		return "", flowread.ErrMalformed
	}
	raw, err := json.Marshal(snapshot)
	if err != nil || len(raw) > flowread.MaxTransportBytes {
		return "", flowread.ErrLimit
	}
	var frozen flowread.Snapshot
	if json.Unmarshal(raw, &frozen) != nil {
		return "", flowread.ErrMalformed
	}
	nonce := make([]byte, 16)
	if _, err = rand.Read(nonce); err != nil {
		return "", ErrUnavailable
	}
	id := hex.EncodeToString(nonce)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanup()
	for len(s.sessions) >= MaxSessions || s.bytes+len(raw) > MaxSerializedBytes {
		var victim *session
		for _, entry := range s.sessions {
			if victim == nil || entry.order < victim.order {
				victim = entry
			}
		}
		if victim == nil {
			return "", flowread.ErrLimit
		}
		s.remove(victim.id)
	}
	s.order++
	s.sessions[id] = &session{id: id, data: frozen, generation: generation, expires: s.now().Add(IdleTTL), order: s.order, bytes: len(raw)}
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
	matched := make([]flowread.Record, 0, len(entry.data.Records))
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
	page := Page{Snapshot: s.metadata(entry), Filter: filter, Cursor: cursor, Offset: offset, Limit: limit, Records: cloneRows(matched[offset:end]), Summary: Summarize(matched, entry.data.Query.Outcome)}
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
	if entry.generation != generation {
		s.remove(id)
		return nil, ErrSourceChanged
	}
	s.order++
	entry.order = s.order
	entry.expires = s.now().Add(IdleTTL)
	return entry, nil
}
func (s *Store) cleanup() {
	now := s.now()
	for id, entry := range s.sessions {
		if !now.Before(entry.expires) {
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
	feeds := append([]flowread.FeedCoverage(nil), entry.data.Feeds...)
	for i := range feeds {
		feeds[i].Oldest = cloneNumber(feeds[i].Oldest)
	}
	remaining := entry.expires.Sub(s.now()).Milliseconds()
	if remaining < 0 {
		remaining = 0
	}
	return Metadata{ID: entry.id, Query: entry.data.Query, CapturedAt: entry.data.CapturedAt, ExpiresAt: entry.expires.UnixMilli(), ExpiresInMS: remaining, Coverage: entry.data.Coverage, Feeds: feeds, RawCount: entry.data.RawCount, TotalRecords: len(entry.data.Records)}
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
	if err != nil || offset < 0 || offset > flowread.MaxRecords || !hmac.Equal([]byte(cursor), []byte(s.cursor(id, filter, limit, offset))) {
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
func validLimit(n int) bool { return n == 10 || n == 25 || n == 50 || n == 100 }
func hexID(value string, size int) bool {
	if len(value) != size || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
func Match(row flowread.Record, filter string) bool {
	if filter == "" {
		return true
	}
	for _, value := range []string{row.Device, row.DeviceIP, row.Peer, row.PeerName, row.PeerDevice, row.Protocol, row.Direction, row.Rule, row.Reason} {
		if strings.Contains(strings.ToLower(value), filter) {
			return true
		}
	}
	return false
}

type byteCounter struct {
	sum      float64
	rows     int
	overflow bool
}

func (c *byteCounter) add(value *float64) {
	if value == nil {
		return
	}
	c.rows++
	if c.sum > flowread.MaxSafeNumber-*value {
		c.overflow = true
	} else {
		c.sum += *value
	}
}
func (c byteCounter) value() *float64 {
	if c.rows == 0 || c.overflow {
		return nil
	}
	value := c.sum
	return &value
}
func Summarize(rows []flowread.Record, outcome string) Summary {
	summary := Summary{Rows: len(rows), Histogram: []Bucket{}}
	type bucketTotals struct {
		count            int
		upload, download byteCounter
	}
	bins := map[int64]*bucketTotals{}
	var upload, download byteCounter
	for _, row := range rows {
		if row.Outcome == "blocked" {
			summary.Blocked++
		}
		timestamp := int64(math.Floor(row.Timestamp/3600)) * 3600
		bin := bins[timestamp]
		if bin == nil {
			bin = &bucketTotals{}
			bins[timestamp] = bin
		}
		bin.count++
		bin.upload.add(row.Upload)
		bin.download.add(row.Download)
		upload.add(row.Upload)
		download.add(row.Download)
	}
	summary.Upload, summary.Download = upload.value(), download.value()
	summary.UploadRows, summary.DownloadRows = upload.rows, download.rows
	summary.UploadOverflow, summary.DownloadOverflow = upload.overflow, download.overflow
	if len(rows) > 0 && outcome == "all" {
		percent := float64(summary.Blocked) / float64(len(rows)) * 100
		summary.BlockedPercent = &percent
	}
	for timestamp, bin := range bins {
		summary.Histogram = append(summary.Histogram, Bucket{Timestamp: timestamp, Count: bin.count, Upload: bin.upload.value(), Download: bin.download.value(), UploadRows: bin.upload.rows, DownloadRows: bin.download.rows, UploadOverflow: bin.upload.overflow, DownloadOverflow: bin.download.overflow})
	}
	sort.Slice(summary.Histogram, func(i, j int) bool { return summary.Histogram[i].Timestamp < summary.Histogram[j].Timestamp })
	return summary
}
func cloneNumber(value *float64) *float64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
func cloneRow(row flowread.Record) flowread.Record {
	row.Upload = cloneNumber(row.Upload)
	row.Download = cloneNumber(row.Download)
	row.Count = cloneNumber(row.Count)
	row.Duration = cloneNumber(row.Duration)
	row.DevicePort = cloneNumber(row.DevicePort)
	row.PeerPort = cloneNumber(row.PeerPort)
	return row
}
func cloneRows(rows []flowread.Record) []flowread.Record {
	out := make([]flowread.Record, len(rows))
	for i, row := range rows {
		out[i] = cloneRow(row)
	}
	return out
}

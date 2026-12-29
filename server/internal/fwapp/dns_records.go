package fwapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

var (
	ErrDNSRecordsUnavailable = errors.New("custom DNS records unavailable")
	ErrDNSRecordsConflict    = errors.New("DNS record changed; reload before applying")
	ErrDNSRecordsInvalid     = errors.New("invalid DNS record changes; use a domain or leading wildcard and one IPv4 or IPv6 address")
	ErrDNSRecordsUncertain   = errors.New("DNS record update could not be confirmed; reload before retrying")
	dnsRecordsMutation       sync.Mutex
	dnsLabel                 = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	dnsRecordID              = regexp.MustCompile(`^[0-9]{1,20}$`)
)

type DNSRecordScope struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}
type DNSRecord struct {
	ID             string           `json:"id"`
	Domain         string           `json:"domain"`
	Answer         string           `json:"answer,omitempty"`
	AnswerWithheld bool             `json:"answer_withheld,omitempty"`
	Notes          string           `json:"notes,omitempty"`
	Action         string           `json:"action"`
	Type           string           `json:"type"`
	ExactMatch     *bool            `json:"exact_match,omitempty"`
	Scopes         []DNSRecordScope `json:"scopes"`
	ScopeKnown     bool             `json:"scope_known"`
	Revision       string           `json:"revision"`
	Writable       bool             `json:"writable"`
}
type DNSRecordsView struct {
	Records []DNSRecord `json:"records"`
	Omitted int         `json:"omitted,omitempty"`
}
type DNSRecordsPatch struct {
	ID       string  `json:"id"`
	Revision string  `json:"revision"`
	Domain   *string `json:"domain,omitempty"`
	Answer   *string `json:"answer,omitempty"`
	Notes    *string `json:"notes,omitempty"`
}
type DNSRecordsUpdate struct {
	Record  DNSRecord  `json:"record"`
	Changed bool       `json:"changed"`
	Before  *DNSRecord `json:"-"`
}
type dnsRecordsState struct {
	view       DNSRecordsView
	raw        map[string]map[string]json.RawMessage
	generation uint64
}

func dnsString(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return value
}
func dnsCanonical(record map[string]json.RawMessage) []byte {
	copy := map[string]json.RawMessage{}
	for key, value := range record {
		switch key {
		case "updatedTime", "hitCount", "lastHitTs", "lastHitFlow", "activatedTime", "lastActivatedTime":
			continue
		}
		copy[key] = value
	}
	raw, _ := json.Marshal(copy)
	return raw
}
func dnsDomain(value string) (string, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	domain := strings.TrimPrefix(value, "*.")
	if len(domain) == 0 || len(domain) > 253 || net.ParseIP(domain) != nil {
		return "", false
	}
	for _, label := range strings.Split(domain, ".") {
		if !dnsLabel.MatchString(label) {
			return "", false
		}
	}
	return value, true
}
func parseDNSRecords(data []byte) (dnsRecordsState, error) {
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil {
		return dnsRecordsState{}, ErrDNSRecordsUnavailable
	}
	var rows []json.RawMessage
	if raw := root["policyRules"]; len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &rows) != nil {
		return dnsRecordsState{}, ErrDNSRecordsUnavailable
	}
	state := dnsRecordsState{view: DNSRecordsView{Records: []DNSRecord{}}, raw: map[string]map[string]json.RawMessage{}}
	for _, raw := range rows {
		row := protectionObject(raw)
		action := dnsString(row["action"])
		if action != "address" && action != "resolve" {
			continue
		}
		if len(state.view.Records) >= 256 {
			state.view.Omitted++
			continue
		}
		id := dnsString(row["pid"])
		if !dnsRecordID.MatchString(id) {
			continue
		}
		if _, exists := state.raw[id]; exists {
			return dnsRecordsState{}, ErrDNSRecordsUnavailable
		}
		record := DNSRecord{ID: id, Domain: boundedEventText(dnsString(row["target"])), Answer: boundedEventText(dnsString(row["resolver"])), Notes: boundedEventText(dnsString(row["notes"])), Action: action, Type: boundedEventText(dnsString(row["type"])), ExactMatch: protectionBool(row["domainExactMatch"]), Scopes: []DNSRecordScope{}}
		if record.Answer != "" && net.ParseIP(dnsString(row["resolver"])) == nil {
			record.Answer = ""
			record.AnswerWithheld = true
		}
		supportedScopes := true
		for _, meta := range []struct{ key, kind string }{{"scope", "device"}, {"tag", "tag"}, {"intfs", "network"}, {"guids", "identity"}, {"parentRgId", "rule_group"}} {
			field, exists := row[meta.key]
			if !exists {
				continue
			}
			var ids []string
			if meta.key == "parentRgId" {
				var id string
				if string(field) != "null" && json.Unmarshal(field, &id) != nil {
					supportedScopes = false
					continue
				}
				if id != "" {
					ids = []string{id}
				}
			} else if string(field) != "null" && json.Unmarshal(field, &ids) != nil {
				supportedScopes = false
				continue
			}
			if len(ids) > 64 {
				supportedScopes = false
				ids = ids[:64]
			}
			for _, scope := range ids {
				if strings.TrimSpace(scope) == "" || boundedEventText(scope) != scope {
					supportedScopes = false
					continue
				}
				record.Scopes = append(record.Scopes, DNSRecordScope{Kind: meta.kind, ID: boundedEventText(scope)})
			}
		}
		canonical := dnsCanonical(row)
		sum := sha256.Sum256(canonical)
		record.Revision = hex.EncodeToString(sum[:])
		_, domainOK := dnsDomain(dnsString(row["target"]))
		record.ScopeKnown = supportedScopes
		record.Writable = !ruleReadOnly(dnsString(row["purpose"]), dnsString(row["method"]), dnsString(row["notes"])) && (action == "address" || action == "resolve") && (record.Type == "domain" || record.Type == "dns") && domainOK && net.ParseIP(dnsString(row["resolver"])) != nil && supportedScopes && record.Domain == dnsString(row["target"]) && record.Answer == dnsString(row["resolver"]) && record.Notes == dnsString(row["notes"])
		state.raw[id] = row
		state.view.Records = append(state.view.Records, record)
	}
	return state, nil
}
func (s *Service) readDNSRecords(ctx context.Context) (dnsRecordsState, error) {
	if !s.secretsReady() {
		return dnsRecordsState{}, ErrDNSRecordsUnavailable
	}
	s.mu.Lock()
	generation := s.pairGeneration
	creds, paired, err := s.vault.Load()
	fetch := s.fetchInitFn
	lan := s.lan
	s.mu.Unlock()
	if err != nil || !paired || creds.SymKey == "" {
		return dnsRecordsState{}, ErrNotPaired
	}
	var raw json.RawMessage
	if fetch != nil {
		raw, err = fetch(ctx, creds)
	} else {
		raw, err = lan.FetchInit(ctx, creds)
	}
	if err != nil {
		return dnsRecordsState{}, ErrDNSRecordsUnavailable
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return dnsRecordsState{}, ErrNotPaired
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return dnsRecordsState{}, ErrDNSRecordsUnavailable
	}
	state, err := parseDNSRecords(data)
	state.generation = generation
	return state, err
}
func (s *Service) GetDNSRecords(ctx context.Context) (DNSRecordsView, error) {
	state, err := s.readDNSRecords(ctx)
	return state.view, err
}
func (s *Service) UpdateDNSRecords(ctx context.Context, patch DNSRecordsPatch) (DNSRecordsUpdate, error) {
	dnsRecordsMutation.Lock()
	defer dnsRecordsMutation.Unlock()
	result := DNSRecordsUpdate{}
	if !dnsRecordID.MatchString(patch.ID) || !ValidDoHRevision(patch.Revision) {
		return result, ErrDNSRecordsInvalid
	}
	value := map[string]any{"pid": patch.ID}
	if patch.Domain != nil {
		domain, ok := dnsDomain(*patch.Domain)
		if !ok {
			return result, ErrDNSRecordsInvalid
		}
		value["target"] = domain
	}
	if patch.Answer != nil {
		ip := net.ParseIP(strings.TrimSpace(*patch.Answer))
		if ip == nil {
			return result, ErrDNSRecordsInvalid
		}
		value["resolver"] = ip.String()
	}
	if patch.Notes != nil {
		if !utf8.ValidString(*patch.Notes) || len(*patch.Notes) > 200 || strings.ContainsAny(*patch.Notes, "\x00\r") {
			return result, ErrDNSRecordsInvalid
		}
		value["notes"] = *patch.Notes
	}
	state, err := s.readDNSRecords(ctx)
	if err != nil {
		return result, err
	}
	var current *DNSRecord
	for _, record := range state.view.Records {
		if record.ID == patch.ID {
			copy := record
			current = &copy
			break
		}
	}
	if current == nil || current.Revision != patch.Revision {
		return result, ErrDNSRecordsConflict
	}
	if !current.Writable {
		return result, ErrDNSRecordsInvalid
	}
	result.Before = current
	result.Record = *current
	original := state.raw[patch.ID]
	expected := map[string]json.RawMessage{}
	for key, raw := range original {
		expected[key] = raw
	}
	for key, field := range value {
		if key == "pid" {
			continue
		}
		if key == "notes" && field == "" {
			delete(expected, key)
		} else {
			encoded, _ := json.Marshal(field)
			expected[key] = encoded
		}
	}
	if bytes.Equal(dnsCanonical(original), dnsCanonical(expected)) {
		return result, nil
	}
	s.mu.Lock()
	if state.generation != s.pairGeneration {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	creds, paired, loadErr := s.vault.Load()
	if loadErr != nil || !paired || creds.SymKey == "" {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	_, sendErr := s.send(ctx, creds, MTypeCmd, map[string]any{"item": "policy:update", "value": value}, "0.0.0.0")
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrDNSRecordsUncertain
	}
	after, readErr := s.readDNSRecords(ctx)
	s.mu.Lock()
	changed := state.generation != s.pairGeneration
	confirmed := readErr == nil && !changed && bytes.Equal(dnsCanonical(expected), dnsCanonical(after.raw[patch.ID]))
	if confirmed {
		s.obsCache.Clear()
		s.features.Clear()
		s.rules.Clear()
		s.clearPersistedRulesCache()
	}
	s.mu.Unlock()
	if changed {
		return result, ErrNotPaired
	}
	if !confirmed {
		return result, ErrDNSRecordsUncertain
	}
	for _, record := range after.view.Records {
		if record.ID == patch.ID {
			result.Record = record
		}
	}
	result.Changed = true
	return result, nil
}
func DNSRecordsHistory(record DNSRecord, patch DNSRecordsPatch) map[string]any {
	out := map[string]any{}
	if patch.Domain != nil {
		out["domain"] = record.Domain
	}
	if patch.Answer != nil {
		out["answer"] = record.Answer
	}
	if patch.Notes != nil {
		out["notes"] = record.Notes
	}
	return out
}

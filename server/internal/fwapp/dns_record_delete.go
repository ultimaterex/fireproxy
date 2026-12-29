package fwapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
)

var ErrDNSDeleteUncertain = errors.New("DNS removal could not be confirmed; reload and inspect records before further action")

type DNSRecordDeleteResult struct {
	Deleted   bool       `json:"deleted"`
	Before    *DNSRecord `json:"-"`
	Attempted bool       `json:"-"`
}

func (s *Service) DeleteDNSRecord(ctx context.Context, id, revision string) (DNSRecordDeleteResult, error) {
	dnsRecordsMutation.Lock()
	defer dnsRecordsMutation.Unlock()
	result := DNSRecordDeleteResult{}
	if !dnsRecordID.MatchString(id) || !ValidDoHRevision(revision) {
		return result, ErrDNSRecordsInvalid
	}
	state, err := s.readDNSRecords(ctx)
	if err != nil {
		return result, err
	}
	for _, record := range state.view.Records {
		if record.ID == id {
			copy := record
			result.Before = &copy
			break
		}
	}
	if result.Before == nil || result.Before.Revision != revision {
		return result, ErrDNSRecordsConflict
	}
	if !result.Before.Writable || (result.Before.Action != "address" && result.Before.Action != "resolve") {
		return result, ErrDNSRecordsInvalid
	}
	// Init may be filtered. Confirm the exact stored policy before deletion, and
	// require an explicit exact-policy 404 afterward instead of list absence.
	raw, err := s.sendGet(ctx, map[string]any{"item": "policy", "value": map[string]any{"pid": id}})
	if err != nil {
		return result, ErrDNSRecordsUnavailable
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return result, ErrDNSRecordsConflict
	}
	exact := protectionObject(data)
	if dnsString(exact["pid"]) != id || !bytes.Equal(dnsDeleteCanonical(state.raw[id]), dnsDeleteCanonical(exact)) {
		return result, ErrDNSRecordsConflict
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
	result.Attempted = true
	reply, sendErr := s.send(ctx, creds, MTypeCmd, map[string]any{"item": "policy:delete", "value": map[string]any{"policyID": id}}, "0.0.0.0")
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrDNSDeleteUncertain
	}
	acknowledged, parseErr := unwrapCmdData(reply)
	ack := protectionObject(acknowledged)
	if parseErr != nil || dnsString(ack["pid"]) != id || protectionBool(ack["deleted"]) == nil || !*protectionBool(ack["deleted"]) {
		return result, ErrDNSDeleteUncertain
	}
	after, readErr := s.sendGet(ctx, map[string]any{"item": "policy", "value": map[string]any{"pid": id}})
	var missing struct {
		Code int `json:"code"`
	}
	confirmed := readErr == nil && json.Unmarshal(after, &missing) == nil && missing.Code == 404
	s.mu.Lock()
	changed := state.generation != s.pairGeneration
	if confirmed && !changed {
		s.obsCache.Clear()
		s.features.Clear()
		s.rules.Clear()
		s.clearPersistedRulesCache()
	}
	s.mu.Unlock()
	if !confirmed || changed {
		return result, ErrDNSDeleteUncertain
	}
	result.Deleted = true
	return result, nil
}

func dnsDeleteCanonical(fields map[string]json.RawMessage) []byte {
	copy := map[string]json.RawMessage{}
	for key, value := range fields {
		if key != "alarmMessage" && key != "alarmTimestamp" {
			copy[key] = value
		}
	}
	return dnsCanonical(copy)
}

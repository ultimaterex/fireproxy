package fwapp

import (
	"context"
	"fireproxy/server/internal/mspalarms"
	"time"
)

// SetMSPAlarmReader installs optional read-only configuration. It performs no
// source read and exposes neither the configured origin nor the PAT file/token.
func (s *Service) SetMSPAlarmReader(reader mspalarms.Reader) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mspAlarmReader = reader
	s.mspAlarmGeneration++
}
func (s *Service) GetMSPAlarms(ctx context.Context, period, state string) (mspalarms.Capture, error) {
	if !mspalarms.ValidQuery(period, state) {
		return mspalarms.Capture{}, mspalarms.ErrInvalid
	}
	s.mu.Lock()
	reader, providerGeneration, generation := s.mspAlarmReader, s.mspAlarmGeneration, s.pairGeneration
	if reader == nil {
		s.mu.Unlock()
		return mspalarms.Capture{}, mspalarms.ErrUnconfigured
	}
	if !s.secretsReady() {
		s.mu.Unlock()
		return mspalarms.Capture{}, ErrNotPaired
	}
	creds, paired, err := s.vault.Load()
	gid := mspalarms.CanonicalGID(creds.Gid)
	if err != nil || !paired || creds.SymKey == "" || gid == "" {
		s.mu.Unlock()
		return mspalarms.Capture{}, ErrNotPaired
	}
	s.mu.Unlock()
	capture, readErr := reader.Capture(ctx, gid, period, state, time.Now())
	s.mu.Lock()
	changed := generation != s.pairGeneration || providerGeneration != s.mspAlarmGeneration
	current, currentPaired, loadErr := s.vault.Load()
	if loadErr != nil || !currentPaired || current.SymKey == "" || mspalarms.CanonicalGID(current.Gid) != gid {
		changed = true
	}
	s.mu.Unlock()
	if changed {
		return mspalarms.Capture{}, ErrNotPaired
	}
	if capture.Source != "" && capture.Validate(period, state) != nil {
		return mspalarms.Capture{}, mspalarms.ErrUnavailable
	}
	if readErr != nil {
		return capture, readErr
	}
	if capture.Source == "" || !capture.TraversalComplete {
		return mspalarms.Capture{}, mspalarms.ErrUnavailable
	}
	return capture, nil
}

package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// DeviceUsage is a router-reported billing-cycle observation, not a complete
// accounting guarantee. Missing counters and gaps remain unknown.
type DeviceUsage struct {
	Target     string       `json:"target"`
	Begin      *float64     `json:"begin,omitempty"`
	End        *float64     `json:"end,omitempty"`
	Upload     *float64     `json:"upload,omitempty"`
	Download   *float64     `json:"download,omitempty"`
	Points     []UsagePoint `json:"points"`
	CapturedAt int64        `json:"captured_at"`
}

func (s *Service) GetDeviceUsage(ctx context.Context, target string) (DeviceUsage, error) {
	mac, err := ParseMAC(target)
	if err != nil {
		return DeviceUsage{}, err
	}
	token := s.BeginCaptureIdentity()
	if token.reason != "" {
		return DeviceUsage{}, ErrNotPaired
	}
	c, ok, err := s.vault.Load()
	if err != nil || !ok || c.SymKey == "" {
		return DeviceUsage{}, ErrNotPaired
	}
	if !s.CaptureIdentityCurrent(token) {
		return DeviceUsage{}, ErrNotPaired
	}
	raw, err := s.send(ctx, c, MTypeGet, map[string]any{"item": "monthlyDataUsage", "value": map[string]any{}}, mac)
	if err != nil {
		return DeviceUsage{}, err
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return DeviceUsage{}, err
	}
	if !s.CaptureIdentityCurrent(token) {
		return DeviceUsage{}, ErrNotPaired
	}
	wrapped, err := json.Marshal(map[string]json.RawMessage{"device": data})
	if err != nil {
		return DeviceUsage{}, err
	}
	parsed, err := parseUsage(wrapped)
	if err != nil || len(parsed.WANs) != 1 {
		return DeviceUsage{}, fmt.Errorf("device usage unavailable")
	}
	row := parsed.WANs[0]
	if row.Begin != nil && row.End != nil && *row.End <= *row.Begin {
		return DeviceUsage{}, fmt.Errorf("invalid device usage period")
	}
	if ctx.Err() != nil {
		return DeviceUsage{}, ctx.Err()
	}
	if !s.CaptureIdentityCurrent(token) {
		return DeviceUsage{}, ErrNotPaired
	}
	return DeviceUsage{Target: mac, Begin: row.Begin, End: row.End, Upload: row.Upload, Download: row.Download, Points: row.Points, CapturedAt: time.Now().Unix()}, nil
}

package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

type DeviceNeighbors struct {
	Target     string           `json:"target"`
	CapturedAt int64            `json:"captured_at"`
	SourceRows int              `json:"source_rows"`
	Omitted    int              `json:"omitted"`
	Neighbors  []DeviceNeighbor `json:"neighbors"`
}
type DeviceNeighbor struct {
	MAC           string   `json:"mac"`
	Count         *float64 `json:"count,omitempty"`
	First         *float64 `json:"first,omitempty"`
	Last          *float64 `json:"last,omitempty"`
	Duration      *float64 `json:"duration,omitempty"`
	SentBytes     *float64 `json:"sent_bytes,omitempty"`
	ReceivedBytes *float64 `json:"received_bytes,omitempty"`
}

// Local neighbor summaries are pruned and retained observations, not live topology.
func (s *Service) GetDeviceNeighbors(ctx context.Context, target string) (DeviceNeighbors, error) {
	mac, err := ParseMAC(target)
	if err != nil {
		return DeviceNeighbors{}, err
	}
	token := s.BeginCaptureIdentity()
	if token.reason != "" {
		return DeviceNeighbors{}, ErrNotPaired
	}
	c, ok, err := s.vault.Load()
	if err != nil || !ok || c.SymKey == "" || !s.CaptureIdentityCurrent(token) {
		return DeviceNeighbors{}, ErrNotPaired
	}
	raw, err := s.send(ctx, c, MTypeGet, map[string]any{"item": "neighborsLocal", "value": map[string]any{}}, mac)
	if err != nil {
		return DeviceNeighbors{}, err
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return DeviceNeighbors{}, err
	}
	if ctx.Err() != nil {
		return DeviceNeighbors{}, ctx.Err()
	}
	if !s.CaptureIdentityCurrent(token) {
		return DeviceNeighbors{}, ErrNotPaired
	}
	out, err := parseDeviceNeighbors(data)
	if err != nil {
		return DeviceNeighbors{}, err
	}
	if ctx.Err() != nil {
		return DeviceNeighbors{}, ctx.Err()
	}
	if !s.CaptureIdentityCurrent(token) {
		return DeviceNeighbors{}, ErrNotPaired
	}
	out.Target = mac
	out.CapturedAt = time.Now().Unix()
	return out, nil
}
func parseDeviceNeighbors(data json.RawMessage) (DeviceNeighbors, error) {
	root := protectionObject(data)
	if root == nil {
		return DeviceNeighbors{}, fmt.Errorf("neighbors unavailable")
	}
	out := DeviceNeighbors{SourceRows: len(root), Neighbors: []DeviceNeighbor{}}
	ids := make([]string, 0, len(root))
	for id := range root {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	seen := map[string]bool{}
	for _, id := range ids {
		mac, err := ParseMAC(id)
		row := protectionObject(root[id])
		if err != nil || !strings.EqualFold(mac, id) || seen[mac] || row == nil || len(out.Neighbors) >= 100 {
			out.Omitted++
			continue
		}
		seen[mac] = true
		out.Neighbors = append(out.Neighbors, DeviceNeighbor{MAC: mac, Count: adBlockCount(row["count"]), First: protectionTimestamp(row["cts"]), Last: protectionTimestamp(row["ts"]), Duration: usageNumber(row["du"]), SentBytes: adBlockCount(row["ob"]), ReceivedBytes: adBlockCount(row["rb"])})
	}
	return out, nil
}

package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"time"
)

// RemoteNeighbor is an allowlisted retained aggregate, not a current connection.
type RemoteNeighbor struct {
	Address       string   `json:"address"`
	Count         *float64 `json:"count,omitempty"`
	First         *float64 `json:"first,omitempty"`
	Last          *float64 `json:"last,omitempty"`
	Duration      *float64 `json:"duration,omitempty"`
	SentBytes     *float64 `json:"sent_bytes,omitempty"`
	ReceivedBytes *float64 `json:"received_bytes,omitempty"`
}
type DeviceRemoteNeighbors struct {
	Target     string           `json:"target"`
	CapturedAt int64            `json:"captured_at"`
	SourceRows int              `json:"source_rows"`
	Omitted    int              `json:"omitted"`
	Neighbors  []RemoteNeighbor `json:"neighbors"`
}

func (s *Service) GetDeviceRemoteNeighbors(ctx context.Context, target string) (DeviceRemoteNeighbors, error) {
	mac, err := ParseMAC(target)
	if err != nil {
		return DeviceRemoteNeighbors{}, err
	}
	token := s.BeginCaptureIdentity()
	if token.reason != "" {
		return DeviceRemoteNeighbors{}, ErrNotPaired
	}
	c, ok, err := s.vault.Load()
	if err != nil || !ok || c.SymKey == "" || !s.CaptureIdentityCurrent(token) {
		return DeviceRemoteNeighbors{}, ErrNotPaired
	}
	raw, err := s.send(ctx, c, MTypeGet, map[string]any{"item": "neighbors", "value": map[string]any{}}, mac)
	if err != nil {
		return DeviceRemoteNeighbors{}, err
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return DeviceRemoteNeighbors{}, err
	}
	if ctx.Err() != nil {
		return DeviceRemoteNeighbors{}, ctx.Err()
	}
	if !s.CaptureIdentityCurrent(token) {
		return DeviceRemoteNeighbors{}, ErrNotPaired
	}
	out, err := parseDeviceRemoteNeighbors(data)
	if err != nil {
		return DeviceRemoteNeighbors{}, err
	}
	if ctx.Err() != nil {
		return DeviceRemoteNeighbors{}, ctx.Err()
	}
	if !s.CaptureIdentityCurrent(token) {
		return DeviceRemoteNeighbors{}, ErrNotPaired
	}
	out.Target, out.CapturedAt = mac, time.Now().Unix()
	return out, nil
}

func parseDeviceRemoteNeighbors(data json.RawMessage) (DeviceRemoteNeighbors, error) {
	root := protectionObject(data)
	if root == nil {
		return DeviceRemoteNeighbors{}, fmt.Errorf("remote neighbors unavailable")
	}
	out := DeviceRemoteNeighbors{SourceRows: len(root), Neighbors: []RemoteNeighbor{}}
	ids := make([]string, 0, len(root))
	for id := range root {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	seen := map[string]bool{}
	for _, id := range ids {
		ip := net.ParseIP(id)
		row := protectionObject(root[id])
		if ip == nil || ip.IsUnspecified() || row == nil {
			out.Omitted++
			continue
		}
		canonical := ip.String()
		if seen[canonical] || len(out.Neighbors) >= 100 {
			out.Omitted++
			continue
		}
		seen[canonical] = true
		out.Neighbors = append(out.Neighbors, RemoteNeighbor{Address: canonical, Count: adBlockCount(row["count"]), First: protectionTimestamp(row["cts"]), Last: protectionTimestamp(row["ts"]), Duration: usageNumber(row["du"]), SentBytes: adBlockCount(row["ob"]), ReceivedBytes: adBlockCount(row["rb"])})
	}
	return out, nil
}

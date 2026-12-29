package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"time"
)

var appUsageID = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

type DeviceAppUsage struct {
	Target     string              `json:"target"`
	Begin      int64               `json:"begin"`
	End        int64               `json:"end"`
	CapturedAt int64               `json:"captured_at"`
	Apps       []DeviceAppUsageRow `json:"apps"`
	Omitted    int                 `json:"omitted"`
}
type DeviceAppUsageRow struct {
	ID            string   `json:"id"`
	Category      string   `json:"category,omitempty"`
	TotalMinutes  *float64 `json:"total_minutes,omitempty"`
	UniqueMinutes *float64 `json:"unique_minutes,omitempty"`
}

// Read a fixed one-hour window for one explicitly selected device. No raw
// intervals, device identities from the result, or arbitrary filters leave it.
func (s *Service) GetDeviceAppUsage(ctx context.Context, target string) (DeviceAppUsage, error) {
	mac, err := ParseMAC(target)
	if err != nil {
		return DeviceAppUsage{}, err
	}
	token := s.BeginCaptureIdentity()
	if token.reason != "" {
		return DeviceAppUsage{}, ErrNotPaired
	}
	c, ok, err := s.vault.Load()
	if err != nil || !ok || c.SymKey == "" || !s.CaptureIdentityCurrent(token) {
		return DeviceAppUsage{}, ErrNotPaired
	}
	end := time.Now().Unix()
	begin := end - 3600
	raw, err := s.send(ctx, c, MTypeGet, map[string]any{"item": "appTimeUsage", "begin": begin, "end": end, "granularity": "hour", "value": map[string]any{}}, mac)
	if err != nil {
		return DeviceAppUsage{}, err
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return DeviceAppUsage{}, err
	}
	if ctx.Err() != nil {
		return DeviceAppUsage{}, ctx.Err()
	}
	if !s.CaptureIdentityCurrent(token) {
		return DeviceAppUsage{}, ErrNotPaired
	}
	view, err := parseDeviceAppUsage(data)
	if err != nil {
		return DeviceAppUsage{}, err
	}
	if ctx.Err() != nil {
		return DeviceAppUsage{}, ctx.Err()
	}
	if !s.CaptureIdentityCurrent(token) {
		return DeviceAppUsage{}, ErrNotPaired
	}
	view.Target = mac
	view.Begin = begin
	view.End = end
	view.CapturedAt = time.Now().Unix()
	return view, nil
}
func parseDeviceAppUsage(data json.RawMessage) (DeviceAppUsage, error) {
	root := protectionObject(data)
	if root == nil {
		return DeviceAppUsage{}, fmt.Errorf("app usage unavailable")
	}
	apps := protectionObject(root["appTimeUsage"])
	if apps == nil {
		return DeviceAppUsage{}, fmt.Errorf("app usage unavailable")
	}
	out := DeviceAppUsage{Apps: []DeviceAppUsageRow{}}
	ids := make([]string, 0, len(apps))
	for id := range apps {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		row := protectionObject(apps[id])
		if !appUsageID.MatchString(id) || row == nil || len(out.Apps) >= 64 {
			out.Omitted++
			continue
		}
		var category string
		if json.Unmarshal(row["category"], &category) != nil || !appUsageID.MatchString(category) {
			category = ""
		}
		total, unique := usageNumber(row["totalMins"]), adBlockCount(row["uniqueMins"])
		if total == nil && unique == nil {
			out.Omitted++
			continue
		}
		out.Apps = append(out.Apps, DeviceAppUsageRow{ID: id, Category: category, TotalMinutes: total, UniqueMinutes: unique})
	}
	return out, nil
}

package fwapp

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"
)

type LinkedDomains struct {
	Target     string   `json:"target"`
	Domains    []string `json:"domains"`
	SourceRows int      `json:"source_rows"`
	Omitted    int      `json:"omitted"`
	CapturedAt int64    `json:"captured_at"`
}

// Stored router DNS associations, not DNS resolution or proof of an active relationship.
func (s *Service) GetLinkedDomains(ctx context.Context, target string) (LinkedDomains, error) {
	target = strings.TrimSpace(target)
	ip := net.ParseIP(target)
	if ip == nil || ip.IsUnspecified() {
		return LinkedDomains{}, fmt.Errorf("invalid address")
	}
	token := s.BeginCaptureIdentity()
	if token.reason != "" {
		return LinkedDomains{}, ErrNotPaired
	}
	c, ok, err := s.vault.Load()
	if err != nil || !ok || c.SymKey == "" || !s.CaptureIdentityCurrent(token) {
		return LinkedDomains{}, ErrNotPaired
	}
	raw, err := s.send(ctx, c, MTypeGet, map[string]any{"item": "linkedDomains", "value": map[string]any{"target": target, "isDomainPattern": false}}, "0.0.0.0")
	if err != nil {
		return LinkedDomains{}, err
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return LinkedDomains{}, err
	}
	if ctx.Err() != nil {
		return LinkedDomains{}, ctx.Err()
	}
	if !s.CaptureIdentityCurrent(token) {
		return LinkedDomains{}, ErrNotPaired
	}
	out, err := parseLinkedDomains(data)
	if err != nil {
		return LinkedDomains{}, err
	}
	if ctx.Err() != nil {
		return LinkedDomains{}, ctx.Err()
	}
	if !s.CaptureIdentityCurrent(token) {
		return LinkedDomains{}, ErrNotPaired
	}
	out.Target = target
	out.CapturedAt = time.Now().Unix()
	return out, nil
}
func parseLinkedDomains(data json.RawMessage) (LinkedDomains, error) {
	root := protectionObject(data)
	if root == nil {
		return LinkedDomains{}, fmt.Errorf("linked names unavailable")
	}
	var rows []json.RawMessage
	if string(root["domains"]) == "null" || json.Unmarshal(root["domains"], &rows) != nil || rows == nil {
		return LinkedDomains{}, fmt.Errorf("linked names unavailable")
	}
	out := LinkedDomains{Domains: []string{}, SourceRows: len(rows)}
	seen := map[string]bool{}
	for _, raw := range rows {
		var value string
		if json.Unmarshal(raw, &value) != nil {
			out.Omitted++
			continue
		}
		domain, ok := dnsDomain(value)
		if !ok || strings.HasPrefix(domain, "*.") || !strings.Contains(domain, ".") || seen[domain] || len(out.Domains) >= 100 {
			out.Omitted++
			continue
		}
		seen[domain] = true
		out.Domains = append(out.Domains, domain)
	}
	return out, nil
}

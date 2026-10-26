package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"regexp"
	"strings"
	"time"
)

var ErrACLMatchInvalid = errors.New("invalid complete ACL match tuple")
var ErrACLMatchUnavailable = errors.New("ACL rule match unavailable")
var aclMatchID = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)
var aclMatchType = regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`)
var aclMatchDomainLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

// ACLMatchRequest deliberately requires a complete TCP/UDP tuple. Omitting a
// port/protocol changes upstream matching semantics and is not a wildcard query.
type ACLMatchRequest struct {
	LocalMAC    string `json:"local_mac"`
	LocalPort   int    `json:"local_port"`
	RemoteType  string `json:"remote_type"`
	RemoteValue string `json:"remote_value"`
	RemotePort  int    `json:"remote_port"`
	Protocol    string `json:"protocol"`
	Direction   string `json:"direction"`
}

type ACLMatchedRule struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Action string `json:"action,omitempty"` // missing stays unknown
}

// ACLMatchView reports the upstream matcher, never an effective allow/block
// guarantee. In particular a null matchedRule does not establish that a flow is
// allowed: source ipset failures become empty sets and some rule types are not
// matched. DNS/feature/DAP enforcement is outside this matcher.
type ACLMatchView struct {
	Source      string          `json:"source"`
	Coverage    string          `json:"coverage"`
	ReadAt      string          `json:"read_at"`
	MatchedRule *ACLMatchedRule `json:"matched_rule"`
	Limitations []string        `json:"limitations"`
}

func normalizeACLMatch(request ACLMatchRequest) (ACLMatchRequest, error) {
	mac, err := ParseMAC(request.LocalMAC)
	if err != nil || request.LocalPort < 1 || request.LocalPort > 65535 || request.RemotePort < 1 || request.RemotePort > 65535 {
		return request, ErrACLMatchInvalid
	}
	request.LocalMAC = mac
	if request.Protocol != "tcp" && request.Protocol != "udp" {
		return request, ErrACLMatchInvalid
	}
	if request.Direction != "outbound" && request.Direction != "inbound" {
		return request, ErrACLMatchInvalid
	}
	switch request.RemoteType {
	case "ip":
		ip := net.ParseIP(request.RemoteValue)
		if ip == nil {
			return request, ErrACLMatchInvalid
		}
		request.RemoteValue = ip.String()
	case "domain":
		domain := strings.ToLower(request.RemoteValue)
		if len(domain) > 253 || len(domain) == 0 {
			return request, ErrACLMatchInvalid
		}
		for _, label := range strings.Split(domain, ".") {
			if !aclMatchDomainLabel.MatchString(label) {
				return request, ErrACLMatchInvalid
			}
		}
		request.RemoteValue = domain
	default:
		return request, ErrACLMatchInvalid
	}
	return request, nil
}

func (s *Service) GetACLMatch(ctx context.Context, request ACLMatchRequest) (ACLMatchView, error) {
	view := ACLMatchView{Source: "router_acl_match", Coverage: "bounded", Limitations: []string{
		"Cached router rule and ipset state; freshness and complete coverage are not established.",
		"No reported match does not mean allowed: upstream ipset read failures and unsupported target types can omit matches.",
		"This is a rule match, not observed enforcement or effective Ad Block, Safe Search, DAP or MSP protection.",
	}}
	request, err := normalizeACLMatch(request)
	if err != nil {
		return view, err
	}
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	raw, err := s.sendCmd(ctx, map[string]any{"item": "acl:check", "value": map[string]any{
		"localMac": request.LocalMAC, "localPort": request.LocalPort, "remoteType": request.RemoteType, "remoteVal": request.RemoteValue, "remotePort": request.RemotePort, "protocol": request.Protocol, "direction": request.Direction,
	}})
	if err != nil {
		return view, err
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return view, ErrNotPaired
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return view, ErrACLMatchUnavailable
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil || root == nil {
		return view, ErrACLMatchUnavailable
	}
	rule, exists := root["matchedRule"]
	if !exists {
		return view, ErrACLMatchUnavailable
	}
	if string(rule) != "null" {
		fields := protectionObject(rule)
		if fields == nil {
			return view, ErrACLMatchUnavailable
		}
		id := protectionText(fields["pid"])
		if id == "" {
			var n json.Number
			if json.Unmarshal(fields["pid"], &n) == nil {
				id = n.String()
			}
		}
		if !aclMatchID.MatchString(id) {
			return view, ErrACLMatchUnavailable
		}
		typ := protectionText(fields["type"])
		if !aclMatchType.MatchString(typ) {
			return view, ErrACLMatchUnavailable
		}
		action := protectionText(fields["action"])
		if len(fields["action"]) > 0 && action != "allow" && action != "block" && action != "app_block" && action != "match_group" {
			return view, ErrACLMatchUnavailable
		}
		view.MatchedRule = &ACLMatchedRule{ID: id, Type: typ, Action: action}
	}
	view.ReadAt = time.Now().UTC().Format(time.RFC3339Nano)
	return view, nil
}

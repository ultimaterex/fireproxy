package fwapp

import (
	"encoding/json"
	"regexp"
	"sort"
)

var stpInterface = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,15}$`)

type RouterBridgeSTP struct {
	Ports   []RouterBridgeSTPPort `json:"ports"`
	Omitted int                   `json:"omitted"`
}
type RouterBridgeSTPPort struct {
	Interface string `json:"interface"`
	Role      string `json:"role,omitempty"`
	State     string `json:"state,omitempty"`
}

// The upstream init getter turns failures into an empty map and omits some
// bridge types, so an empty map is not evidence that STP is disabled or healthy.
func parseRouterBridgeSTP(raw json.RawMessage) *RouterBridgeSTP {
	source := protectionObject(raw)
	if source == nil {
		return nil
	}
	out := &RouterBridgeSTP{Ports: []RouterBridgeSTPPort{}}
	names := make([]string, 0, len(source))
	for name := range source {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		v := protectionObject(source[name])
		role := protectionEnum(v["role"], "root", "designated", "backup")
		state := protectionEnum(v["state"], "forwarding", "discarding")
		if !stpInterface.MatchString(name) || v == nil || role == "" && state == "" || len(out.Ports) >= 32 {
			out.Omitted++
			continue
		}
		out.Ports = append(out.Ports, RouterBridgeSTPPort{Interface: name, Role: role, State: state})
	}
	return out
}

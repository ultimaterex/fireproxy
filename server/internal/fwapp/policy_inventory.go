package fwapp

import (
	"context"
	"encoding/json"
	"errors"
)

var ErrPolicyInventoryUnavailable = errors.New("complete policy inventory unavailable")

type policyInventory struct {
	Rows []json.RawMessage
	IDs  map[string]bool
}

func (s *Service) readPolicyInventory(ctx context.Context) (policyInventory, error) {
	result := policyInventory{IDs: map[string]bool{}}
	raw, err := s.sendGet(ctx, map[string]any{"item": "policies", "value": map[string]any{"includingDisabled": true, "limit": 4096, "offset": 0}})
	if err != nil {
		return result, ErrPolicyInventoryUnavailable
	}
	data, err := unwrapCmdData(raw)
	if err != nil {
		return result, ErrPolicyInventoryUnavailable
	}
	var source struct {
		Policies []json.RawMessage `json:"policies"`
		Number   *int              `json:"number"`
	}
	if json.Unmarshal(data, &source) != nil || source.Policies == nil || source.Number == nil || *source.Number < 0 || *source.Number > 4096 || len(source.Policies) != *source.Number {
		return result, ErrPolicyInventoryUnavailable
	}
	for _, raw := range source.Policies {
		fields := protectionObject(raw)
		id := protectionText(fields["pid"])
		if id == "" {
			var number json.Number
			if json.Unmarshal(fields["pid"], &number) == nil {
				id = number.String()
			}
		}
		if !queueRuleID.MatchString(id) || result.IDs[id] {
			return result, ErrPolicyInventoryUnavailable
		}
		result.IDs[id] = true
	}
	result.Rows = source.Policies
	return result, nil
}

// Combine count-complete policy rows with independently reported init metadata.
// The index establishes rule coverage; init supplies names and selectable scopes.
func (s *Service) policyInventorySnapshot(ctx context.Context, generation uint64, initData []byte) ([]byte, policyInventory, error) {
	inventory, err := s.readPolicyInventory(ctx)
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return nil, inventory, ErrNotPaired
	}
	if err != nil {
		return nil, inventory, err
	}
	var root map[string]json.RawMessage
	if json.Unmarshal(initData, &root) != nil || root == nil {
		return nil, inventory, ErrPolicyInventoryUnavailable
	}
	rows, _ := json.Marshal(inventory.Rows)
	root["policyRules"] = rows
	combined, err := json.Marshal(root)
	if err != nil {
		return nil, inventory, ErrPolicyInventoryUnavailable
	}
	return combined, inventory, nil
}

package fwapp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
)

type DDNSWAN struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type DDNSWANSelection struct {
	Mode string `json:"mode"`
	ID   string `json:"id,omitempty"`
}

func setDDNSWANView(data []byte, policy map[string]any, view *DDNSConfigView) {
	view.WANs = []DDNSWAN{}
	var root struct {
		Profiles json.RawMessage `json:"networkProfiles"`
	}
	_ = json.Unmarshal(data, &root)
	var profiles map[string]json.RawMessage
	if len(root.Profiles) > 0 && string(root.Profiles) != "null" && json.Unmarshal(root.Profiles, &profiles) == nil && profiles != nil && len(profiles) <= 256 {
		view.WANSelectionAvailable = true
		seen := map[string]bool{}
		for key, raw := range profiles {
			var p struct {
				UUID string `json:"uuid"`
				Type string `json:"type"`
				Intf string `json:"intf"`
			}
			if json.Unmarshal(raw, &p) != nil {
				view.WANSelectionAvailable = false
				break
			}
			if p.Type != "wan" {
				continue
			}
			id := p.UUID
			if id == "" {
				id = key
			}
			if id != key || !protectionScopeID.MatchString(id) || seen[id] || strings.TrimSpace(p.Intf) == "" || len(p.Intf) > 128 || strings.ContainsAny(p.Intf, "\r\n\x00") {
				view.WANSelectionAvailable = false
				break
			}
			seen[id] = true
			view.WANs = append(view.WANs, DDNSWAN{ID: id, Name: p.Intf})
		}
	}
	if !view.WANSelectionAvailable {
		view.WANs = []DDNSWAN{}
	}
	sort.Slice(view.WANs, func(i, j int) bool { return view.WANs[i].ID < view.WANs[j].ID })
	view.WANMode = "automatic"
	if value, exists := policy["wanUUID"]; exists && ddnsSelectorPresent(value) {
		view.WANMode = "unreported"
		if id, ok := value.(string); ok {
			for _, wan := range view.WANs {
				if wan.ID == id {
					view.WANMode = "wan"
					view.WANID = id
				}
			}
		}
	}
	if value, exists := policy["wanIP"]; exists && ddnsSelectorPresent(value) {
		view.AddressOverride = true
	}
	raw, _ := json.Marshal(map[string]any{"policy": policy, "wans": view.WANs, "wan_selection_available": view.WANSelectionAvailable})
	sum := sha256.Sum256(raw)
	view.Revision = hex.EncodeToString(sum[:])
}

func applyDDNSWANSelection(policy map[string]any, view DDNSConfigView, patch DDNSConfigPatch) error {
	if patch.WANSelection == nil {
		if patch.ClearAddressOverride {
			return ErrDDNSConfigInvalid
		}
		return nil
	}
	sel := patch.WANSelection
	if !view.WANSelectionAvailable || (view.AddressOverride && !patch.ClearAddressOverride) || (!view.AddressOverride && patch.ClearAddressOverride) {
		return ErrDDNSConfigInvalid
	}
	switch sel.Mode {
	case "automatic":
		if sel.ID != "" {
			return ErrDDNSConfigInvalid
		}
		delete(policy, "wanUUID")
	case "wan":
		found := false
		for _, wan := range view.WANs {
			if wan.ID == sel.ID {
				found = true
			}
		}
		if !found {
			return ErrDDNSConfigInvalid
		}
		policy["wanUUID"] = sel.ID
	default:
		return ErrDDNSConfigInvalid
	}
	delete(policy, "wanIP")
	return nil
}

func ddnsSelectorPresent(value any) bool {
	if value == nil {
		return false
	}
	text, ok := value.(string)
	return !ok || text != ""
}

func ddnsWANSelectionConfirmed(view DDNSConfigView, patch DDNSConfigPatch) bool {
	if patch.WANSelection == nil {
		return true
	}
	if !view.WANSelectionAvailable || view.AddressOverride {
		return false
	}
	return view.WANMode == patch.WANSelection.Mode && (patch.WANSelection.Mode != "wan" || view.WANID == patch.WANSelection.ID)
}

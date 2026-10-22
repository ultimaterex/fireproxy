package fwapp

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

// AccessInventory contains only allowlisted identity metadata from init eMembers.
// Omission means unavailable, not an empty inventory. Membership is router-cached.
type AccessInventory struct {
	Clients []AccessClient `json:"clients"`
	Omitted int            `json:"omitted,omitempty"`
}

type AccessClient struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	Identity  string `json:"identity,omitempty"`
	LastVisit int64  `json:"last_visit,omitempty"` // Unix seconds, not continuous presence
	PairedAt  int64  `json:"paired_at,omitempty"`  // last pairing, Unix seconds
	Self      bool   `json:"self,omitempty"`
}

type AccessView struct {
	Status      Status           `json:"status"`
	Inventory   *AccessInventory `json:"inventory,omitempty"`
	RefreshedAt string           `json:"refreshed_at,omitempty"`
}

func parseAccessMembers(raw json.RawMessage) *AccessInventory {
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return nil
	}
	var rows []json.RawMessage
	if json.Unmarshal(raw, &rows) != nil {
		return nil
	}
	out := &AccessInventory{Clients: []AccessClient{}}
	seen := map[string]bool{}
	for _, row := range rows {
		var m struct {
			EID       string    `json:"eid"`
			Name      string    `json:"dName"`
			Account   string    `json:"name"`
			LastVisit flexFloat `json:"lastVisit"`
			PairedAt  flexFloat `json:"lastPairTs"`
		}
		if json.Unmarshal(row, &m) != nil || strings.TrimSpace(m.EID) == "" {
			out.Omitted++
			continue
		}
		id := strings.TrimSpace(m.EID)
		if seen[id] {
			out.Omitted++
			continue
		}
		seen[id] = true
		client := AccessClient{ID: id, Name: strings.TrimSpace(m.Name), Identity: strings.TrimSpace(m.Account)}
		// Bound Unix seconds to supported dates. No guess at units for malformed values.
		if m.LastVisit > 0 && m.LastVisit < 253402300800 {
			client.LastVisit = int64(m.LastVisit)
		}
		if m.PairedAt > 0 && m.PairedAt < 253402300800 {
			client.PairedAt = int64(m.PairedAt)
		}
		out.Clients = append(out.Clients, client)
	}
	return out
}

// ListAccess uses the existing bounded init cache; no eptGroup cloud refresh or writes.
func (s *Service) ListAccess(ctx context.Context) (AccessView, error) {
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	view := AccessView{Status: s.Status()}
	if !view.Status.Paired {
		return view, nil
	}
	if err := s.EnsureInit(ctx); err != nil {
		return view, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.pairGeneration {
		return AccessView{}, ErrNotPaired
	}
	creds, paired, err := s.vault.Load()
	if err != nil {
		return AccessView{}, err
	}
	if !paired || creds.SymKey == "" {
		return AccessView{}, ErrNotPaired
	}
	snap, at, ok := s.obsCache.Get()
	if !ok {
		return view, nil
	}
	view.Inventory = snap.Access
	view.RefreshedAt = at.UTC().Format(time.RFC3339)
	if view.Inventory != nil {
		for i := range view.Inventory.Clients {
			view.Inventory.Clients[i].Self = creds.Eid != "" && view.Inventory.Clients[i].ID == creds.Eid
		}
	}
	return view, nil
}

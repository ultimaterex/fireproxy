package fwapp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
)

var (
	ErrQueueUnavailable = errors.New("queue configuration unavailable")
	ErrQueueConflict    = errors.New("queue configuration changed; reload before applying")
	ErrQueueInvalid     = errors.New("invalid queue changes; choose explicit state and integer rates from 1 to 10240 Mbps")
	ErrQueueUncertain   = errors.New("queue update could not be confirmed; reload before retrying")
	queueConfigMutation sync.Mutex
)

type QueueWANEditability struct {
	Policy bool `json:"policy"`
	Rates  bool `json:"rates"`
}
type QueueConfigView struct {
	WANEditability map[string]QueueWANEditability `json:"wan_editability,omitempty"`
	Queue          *QueuePosture                  `json:"queue"`
	Revision       string                         `json:"revision"`
	Writable       bool                           `json:"writable"`
}
type QueueWANPatch struct {
	ID              string `json:"id"`
	UploadEnabled   *bool  `json:"upload_enabled,omitempty"`
	DownloadEnabled *bool  `json:"download_enabled,omitempty"`
	Upload          *int   `json:"upload_mbps,omitempty"`
	Download        *int   `json:"download_mbps,omitempty"`
}

type QueueConfigPatch struct {
	WANs       []QueueWANPatch `json:"wans,omitempty"`
	Revision   string          `json:"revision"`
	Enabled    *bool           `json:"enabled,omitempty"`
	Mode       *string         `json:"mode,omitempty"`
	Discipline *string         `json:"discipline,omitempty"`
	Upload     *int            `json:"upload_mbps,omitempty"`
	Download   *int            `json:"download_mbps,omitempty"`
}
type QueueConfigUpdate struct {
	View    QueueConfigView `json:"view"`
	Changed bool            `json:"changed"`
	Before  *QueuePosture   `json:"-"`
}
type queueConfigState struct {
	qos        any
	app        map[string]any
	view       QueueConfigView
	generation uint64
}

func (s *Service) readQueueConfig(ctx context.Context) (queueConfigState, error) {
	if !s.secretsReady() {
		return queueConfigState{}, ErrQueueUnavailable
	}
	s.mu.Lock()
	generation := s.pairGeneration
	creds, paired, err := s.vault.Load()
	fetch := s.fetchInitFn
	lan := s.lan
	s.mu.Unlock()
	if err != nil || !paired || creds.SymKey == "" {
		return queueConfigState{}, ErrNotPaired
	}
	var raw json.RawMessage
	if fetch != nil {
		raw, err = fetch(ctx, creds)
	} else {
		raw, err = lan.FetchInit(ctx, creds)
	}
	if err != nil {
		return queueConfigState{}, ErrQueueUnavailable
	}
	s.mu.Lock()
	changed := generation != s.pairGeneration
	s.mu.Unlock()
	if changed {
		return queueConfigState{}, ErrNotPaired
	}
	data, err := unwrapInitData(raw)
	if err != nil {
		return queueConfigState{}, ErrQueueUnavailable
	}
	state, err := parseQueueConfig(data)
	state.generation = generation
	return state, err
}

func parseQueueConfig(data []byte) (queueConfigState, error) {
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil {
		return queueConfigState{}, ErrQueueUnavailable
	}
	var policy map[string]json.RawMessage
	if json.Unmarshal(root["policy"], &policy) != nil || policy == nil {
		return queueConfigState{}, ErrQueueUnavailable
	}
	var qos any
	decoder := json.NewDecoder(bytes.NewReader(policy["qos"]))
	decoder.UseNumber()
	if decoder.Decode(&qos) != nil {
		return queueConfigState{}, ErrQueueUnavailable
	}
	switch qos.(type) {
	case bool, map[string]any:
	default:
		return queueConfigState{}, ErrQueueUnavailable
	}
	app := map[string]any{}
	if raw, ok := policy["app"]; ok && string(raw) != "null" {
		decoder = json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if decoder.Decode(&app) != nil || app == nil {
			return queueConfigState{}, ErrQueueUnavailable
		}
	}
	snapshot := parseProtectionInit(data)
	if snapshot == nil || snapshot.Queue == nil {
		return queueConfigState{}, ErrQueueUnavailable
	}
	editability := map[string]QueueWANEditability{}
	qosObject, _ := qos.(map[string]any)
	qosWANs, _ := qosObject["wanConfs"].(map[string]any)
	bandwidth, _ := app["bandwidth"].(map[string]any)
	rateWANs, _ := bandwidth["wanConfs"].(map[string]any)
	for _, wan := range snapshot.Queue.WANs {
		_, policyOK := qosWANs[wan.ID].(map[string]any)
		_, rateOK := rateWANs[wan.ID].(map[string]any)
		editability[wan.ID] = QueueWANEditability{Policy: policyOK, Rates: rateOK}
	}
	encoded, _ := json.Marshal([]any{qos, app})
	sum := sha256.Sum256(encoded)
	return queueConfigState{qos: qos, app: app, view: QueueConfigView{WANEditability: editability, Queue: snapshot.Queue, Revision: hex.EncodeToString(sum[:]), Writable: true}}, nil
}

func (s *Service) GetQueueConfig(ctx context.Context) (QueueConfigView, error) {
	state, err := s.readQueueConfig(ctx)
	return state.view, err
}

func (s *Service) UpdateQueueConfig(ctx context.Context, patch QueueConfigPatch) (QueueConfigUpdate, error) {
	queueConfigMutation.Lock()
	defer queueConfigMutation.Unlock()
	result := QueueConfigUpdate{}
	if !ValidDoHRevision(patch.Revision) || patch.Mode != nil && *patch.Mode != "adaptive" && *patch.Mode != "static" || patch.Discipline != nil && *patch.Discipline != "fq_codel" && *patch.Discipline != "cake" {
		return result, ErrQueueInvalid
	}
	for _, rate := range []*int{patch.Upload, patch.Download} {
		if rate != nil && (*rate < 1 || *rate > 10240) {
			return result, ErrQueueInvalid
		}
	}
	if len(patch.WANs) > 64 {
		return result, ErrQueueInvalid
	}
	seen := map[string]bool{}
	for _, wan := range patch.WANs {
		if wan.ID == "" || seen[wan.ID] {
			return result, ErrQueueInvalid
		}
		seen[wan.ID] = true
		for _, rate := range []*int{wan.Upload, wan.Download} {
			if rate != nil && (*rate < 1 || *rate > 10240) {
				return result, ErrQueueInvalid
			}
		}
	}
	state, err := s.readQueueConfig(ctx)
	if err != nil {
		return result, err
	}
	result.View = state.view
	result.Before = state.view.Queue
	if state.view.Revision != patch.Revision {
		return result, ErrQueueConflict
	}
	original, _ := json.Marshal([]any{state.qos, state.app})
	value := map[string]any{}
	if patch.Enabled != nil || patch.Mode != nil || patch.Discipline != nil {
		qos, ok := state.qos.(map[string]any)
		if !ok {
			qos = map[string]any{"state": state.qos.(bool)}
		}
		if patch.Enabled != nil {
			qos["state"] = *patch.Enabled
		}
		if _, ok := qos["state"].(bool); !ok {
			return result, ErrQueueInvalid
		}
		if patch.Mode != nil {
			qos["mode"] = *patch.Mode
		}
		if patch.Discipline != nil {
			qos["qdisc"] = *patch.Discipline
		}
		state.qos = qos
		value["qos"] = qos
	}
	if patch.Upload != nil || patch.Download != nil {
		bandwidth := map[string]any{}
		if raw, ok := state.app["bandwidth"]; ok && raw != nil {
			var good bool
			bandwidth, good = raw.(map[string]any)
			if !good {
				return result, ErrQueueInvalid
			}
		}
		if patch.Upload != nil {
			bandwidth["upload"] = json.Number(jsonInt(*patch.Upload))
		}
		if patch.Download != nil {
			bandwidth["download"] = json.Number(jsonInt(*patch.Download))
		}
		for _, key := range []string{"upload", "download"} {
			n, ok := queueRate(bandwidth[key])
			if !ok || n < 1 || n > 10240 {
				return result, ErrQueueInvalid
			}
		}
		state.app["bandwidth"] = bandwidth
		value["app"] = state.app
	}

	// Each edit must address an exact WAN identity exposed by the fresh read.
	// Never create a WAN entry, but allow missing fields within that existing entry.
	for _, patchWAN := range patch.WANs {
		known := false
		for _, wan := range state.view.Queue.WANs {
			if wan.ID == patchWAN.ID {
				known = true
			}
		}
		if !known {
			return result, ErrQueueInvalid
		}
		if patchWAN.UploadEnabled != nil || patchWAN.DownloadEnabled != nil {
			qos, ok := state.qos.(map[string]any)
			if !ok {
				return result, ErrQueueInvalid
			}
			wans, ok := qos["wanConfs"].(map[string]any)
			if !ok {
				return result, ErrQueueInvalid
			}
			wan, ok := wans[patchWAN.ID].(map[string]any)
			if !ok {
				return result, ErrQueueInvalid
			}
			if patchWAN.UploadEnabled != nil {
				wan["upload"] = *patchWAN.UploadEnabled
			}
			if patchWAN.DownloadEnabled != nil {
				wan["download"] = *patchWAN.DownloadEnabled
			}
			value["qos"] = qos
		}
		if patchWAN.Upload != nil || patchWAN.Download != nil {
			bandwidth, ok := state.app["bandwidth"].(map[string]any)
			if !ok {
				return result, ErrQueueInvalid
			}
			wans, ok := bandwidth["wanConfs"].(map[string]any)
			if !ok {
				return result, ErrQueueInvalid
			}
			wan, ok := wans[patchWAN.ID].(map[string]any)
			if !ok {
				return result, ErrQueueInvalid
			}
			if patchWAN.Upload != nil {
				wan["upload"] = json.Number(jsonInt(*patchWAN.Upload))
			}
			if patchWAN.Download != nil {
				wan["download"] = json.Number(jsonInt(*patchWAN.Download))
			}
			value["app"] = state.app
		}
	}
	expected, _ := json.Marshal([]any{state.qos, state.app})
	if bytes.Equal(original, expected) {
		return result, nil
	}
	s.mu.Lock()
	if state.generation != s.pairGeneration {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	creds, paired, loadErr := s.vault.Load()
	if loadErr != nil || !paired || creds.SymKey == "" {
		s.mu.Unlock()
		return result, ErrNotPaired
	}
	_, sendErr := s.send(ctx, creds, MTypeSet, map[string]any{"item": "policy", "value": value}, "0.0.0.0")
	s.mu.Unlock()
	if sendErr != nil {
		return result, ErrQueueUncertain
	}
	after, readErr := s.readQueueConfig(ctx)
	actual, _ := json.Marshal([]any{after.qos, after.app})
	if readErr != nil || !bytes.Equal(expected, actual) {
		return result, ErrQueueUncertain
	}
	s.mu.Lock()
	changed := state.generation != s.pairGeneration
	if !changed {
		s.obsCache.Clear()
		s.features.Clear()
	}
	s.mu.Unlock()
	if changed {
		return result, ErrNotPaired
	}
	result.View = after.view
	result.Changed = true
	return result, nil
}

func queueRate(value any) (int, bool) {
	switch n := value.(type) {
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	case string:
		var number json.Number
		if json.Unmarshal([]byte(n), &number) != nil {
			return 0, false
		}
		i, err := number.Int64()
		return int(i), err == nil
	}
	return 0, false
}
func jsonInt(n int) string { raw, _ := json.Marshal(n); return string(raw) }

// History holds changed fields; WAN identities and opaque app settings stay private.
func QueueConfigHistory(queue *QueuePosture, patch QueueConfigPatch) map[string]any {
	if queue == nil {
		return nil
	}
	out := map[string]any{}
	if patch.Enabled != nil {
		out["enabled"] = queue.Enabled
	}
	if patch.Mode != nil {
		out["mode"] = queue.Mode
	}
	if patch.Discipline != nil {
		out["discipline"] = queue.Discipline
	}
	if patch.Upload != nil {
		out["upload_mbps"] = queue.UploadMbps
	}
	if patch.Download != nil {
		out["download_mbps"] = queue.DownloadMbps
	}

	if len(patch.WANs) > 0 {
		entries := []map[string]any{}
		for _, change := range patch.WANs {
			for _, wan := range queue.WANs {
				if wan.ID != change.ID {
					continue
				}
				fields := map[string]any{}
				if change.UploadEnabled != nil {
					fields["upload_enabled"] = wan.UploadEnabled
				}
				if change.DownloadEnabled != nil {
					fields["download_enabled"] = wan.DownloadEnabled
				}
				if change.Upload != nil {
					fields["upload_mbps"] = wan.UploadMbps
				}
				if change.Download != nil {
					fields["download_mbps"] = wan.DownloadMbps
				}
				entries = append(entries, fields)
			}
		}
		out["wan_overrides"] = entries
	}
	return out
}

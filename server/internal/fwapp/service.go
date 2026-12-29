package fwapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"fireproxy/server/internal/dnsauthority"
	"fireproxy/server/internal/mspalarms"
	"fireproxy/server/internal/tplink"
)

// Service owns pairing state and LAN verification.
type Service struct {
	mu             sync.Mutex
	pairGeneration uint64 // invalidates in-flight init and pairing on credential changes
	pairCtx        context.Context
	pairCancel     context.CancelFunc
	vault          *CredentialVault
	lan            *LANClient
	pairFn         func(ctx context.Context, req PairRequest) (Creds, error) // test hook; nil = PairWithCloud
	// fetchInitFn overrides LAN FetchInit (tests).
	fetchInitFn func(ctx context.Context, creds Creds) (json.RawMessage, error)
	// sendFn overrides lan.SendTo (tests).
	sendFn func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error)

	lastPingOK bool
	lastPingAt time.Time
	lastErr    string
	state      string // unpaired | ready | lan-ok | lan-down | error

	rules     RulesCache
	obsCache  ObservatoryCache
	features  FeaturesCache
	initGroup initFlight

	preferInitUntil time.Time // observatory: prefer init over agent until this time

	mspAlarmReader     mspalarms.Reader
	mspAlarmGeneration uint64
	ddnsLookupIP       DNSLookupFunc
	ddnsAuthority      dnsauthority.Resolver
	scanManagement     scanManagementState
	scanSchedule       scanScheduleState
	speedJobs          map[string]*SpeedtestJob
	// IndexSpeedtest merges LAN history into the server catalog (optional).
	IndexSpeedtest func(results []SpeedtestResult)
	// OnSpeedtestQueued runs synchronously after a job is registered, before the worker starts.
	OnSpeedtestQueued func(jobID string)
	// OnSpeedtestDone is called when a StartSpeedtest job reaches done or error (optional).
	OnSpeedtestDone func(job SpeedtestJob)
}

// NewService builds a Service using persist KV and FIREPROXY_SECRETS_KEY.
func NewService(store Store, secretsKeyEnv string) *Service {
	key, _ := tplink.KeyFromEnv(secretsKeyEnv)
	if secretsKeyEnv == "" {
		key, _ = tplink.KeyFromEnv(os.Getenv("FIREPROXY_SECRETS_KEY"))
	}
	return initServiceState(&Service{
		vault: &CredentialVault{Store: store, Key: key},
		lan:   NewLANClient(),
		state: "unpaired",
	})
}

// NewServiceWithVault is for tests.
func NewServiceWithVault(v *CredentialVault, lan *LANClient) *Service {
	if lan == nil {
		lan = NewLANClient()
	}
	return initServiceState(&Service{vault: v, lan: lan, state: "unpaired"})
}

func initServiceState(s *Service) *Service {
	s.state = "unpaired"
	if s.secretsReady() {
		if c, ok, err := s.vault.Load(); err == nil && ok && c.SymKey != "" {
			s.state = "ready"
			s.pairCtx, s.pairCancel = context.WithCancel(context.Background())
		}
	}
	return s
}

func (s *Service) pairCtxLocked() context.Context {
	if s.pairCtx == nil {
		s.pairCtx, s.pairCancel = context.WithCancel(context.Background())
	}
	return s.pairCtx
}

func (s *Service) resetPairCtxLocked(paired bool) {
	if s.pairCancel != nil {
		s.pairCancel()
		s.pairCancel = nil
		s.pairCtx = nil
	}
	s.speedJobs = nil
	if paired {
		s.pairCtx, s.pairCancel = context.WithCancel(context.Background())
	}
}

func (s *Service) loadPairedCreds() (Creds, uint64, context.Context, error) {
	if !s.secretsReady() {
		return Creds{}, 0, nil, fmt.Errorf("FIREPROXY_SECRETS_KEY required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok, err := s.vault.Load()
	if err != nil {
		return Creds{}, 0, nil, err
	}
	if !ok || c.SymKey == "" {
		return Creds{}, 0, nil, ErrNotPaired
	}
	return c, s.pairGeneration, s.pairCtxLocked(), nil
}

func (s *Service) recordLANSuccess(gen uint64, at time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recordLANSuccessLocked(gen, at)
}

func (s *Service) recordLANSuccessLocked(gen uint64, at time.Time) bool {
	if s.pairGeneration != gen {
		return false
	}
	s.lastPingOK = true
	s.lastPingAt = at.UTC()
	s.state = "lan-ok"
	s.lastErr = ""
	return true
}

func (s *Service) recordLANError(gen uint64, err error, at time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recordLANErrorLocked(gen, err, at)
}

func (s *Service) recordLANErrorLocked(gen uint64, err error, at time.Time) bool {
	if s.pairGeneration != gen {
		return false
	}
	s.lastPingOK = false
	s.lastPingAt = at.UTC()
	s.state = "lan-down"
	if err != nil {
		s.lastErr = err.Error()
	} else {
		s.lastErr = ""
	}
	return true
}

func (s *Service) secretsReady() bool {
	return s.vault != nil && len(s.vault.Key) == 32
}

// Status returns non-secret pairing/LAN state.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Status{SecretsReady: s.secretsReady(), State: "unpaired"}
	if !s.secretsReady() {
		st.State = "error"
		st.LastError = "FIREPROXY_SECRETS_KEY not set"
		return st
	}
	c, ok, err := s.vault.Load()
	if err != nil {
		st.State = "error"
		st.LastError = err.Error()
		return st
	}
	if !ok || c.SymKey == "" {
		st.State = "unpaired"
		return st
	}
	st.Paired = true
	st.BoxIP = c.BoxIP
	st.GidHint = gidHint(c.Gid)
	st.Email = c.Email
	st.DeviceName = c.DeviceName
	if !c.PairedAt.IsZero() {
		st.PairedAt = c.PairedAt.UTC().Format(time.RFC3339)
	}
	st.LastPingOK = s.lastPingOK
	if !s.lastPingAt.IsZero() {
		st.LastPingAt = s.lastPingAt.UTC().Format(time.RFC3339)
	}
	st.LastError = s.lastErr
	// Vault is source of truth for paired; ignore stale "unpaired" after restart.
	switch s.state {
	case "lan-ok", "lan-down", "ready", "error":
		st.State = s.state
	default:
		if s.lastPingOK {
			st.State = "lan-ok"
		} else {
			st.State = "ready"
		}
	}
	return st
}

// Pair runs cloud join once, persists creds, then requires LAN ping/init to succeed.
func (s *Service) Pair(ctx context.Context, req PairRequest) (Status, error) {
	if !s.secretsReady() {
		return s.Status(), fmt.Errorf("FIREPROXY_SECRETS_KEY required")
	}
	s.mu.Lock()
	generation := s.pairGeneration
	s.mu.Unlock()
	fn := s.pairFn
	if fn == nil {
		fn = PairWithCloud
	}
	creds, err := fn(ctx, req)
	if err != nil {
		s.mu.Lock()
		if generation != s.pairGeneration {
			s.mu.Unlock()
			return s.Status(), ErrNotPaired
		}
		s.state = "error"
		s.lastErr = err.Error()
		s.mu.Unlock()
		return s.Status(), err
	}
	s.mu.Lock()
	if s.pairGeneration != generation {
		s.mu.Unlock()
		return s.Status(), ErrNotPaired
	}
	if err := s.vault.Save(creds); err != nil {
		s.mu.Unlock()
		return s.Status(), err
	}
	s.pairGeneration++
	generation = s.pairGeneration
	s.resetPairCtxLocked(true)
	s.rules.Clear()
	s.obsCache.Clear()
	s.features.Clear()
	s.clearPersistedRulesCache()
	s.clearPersistedObservatoryCache()
	s.lastPingOK = false
	s.lastPingAt = time.Time{}
	s.state = "ready"
	s.lastErr = ""
	s.mu.Unlock()

	if err := s.lan.PingInitReady(ctx, creds); err != nil {
		if !s.recordLANError(generation, err, time.Now()) {
			return s.Status(), ErrNotPaired
		}
		return s.Status(), fmt.Errorf("paired but LAN verify failed: %w", err)
	}
	if !s.recordLANSuccess(generation, time.Now()) {
		return s.Status(), ErrNotPaired
	}
	return s.Status(), nil
}

// Wake sends Wake-on-LAN for mac via LAN cmd wol:wake (target = MAC).
func (s *Service) Wake(ctx context.Context, mac string) (Status, error) {
	mac, err := ParseMAC(mac)
	if err != nil {
		return s.Status(), err
	}
	c, gen, _, err := s.loadPairedCreds()
	if err != nil {
		return s.Status(), err
	}
	_, err = s.lan.SendTo(ctx, c, MTypeCmd, map[string]any{"item": "wol:wake"}, mac)
	if err != nil {
		if !s.recordLANError(gen, err, time.Now()) {
			return s.Status(), ErrNotPaired
		}
		return s.Status(), err
	}
	if !s.recordLANSuccess(gen, time.Now()) {
		return s.Status(), ErrNotPaired
	}
	return s.Status(), nil
}

// RenameHost sets the Firewalla custom name for mac via LAN set/host.
func (s *Service) RenameHost(ctx context.Context, mac, name string) (Status, error) {
	mac, err := ParseMAC(mac)
	if err != nil {
		return s.Status(), err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return s.Status(), fmt.Errorf("name required")
	}
	if len([]rune(name)) > 64 {
		return s.Status(), fmt.Errorf("name too long")
	}
	c, gen, _, err := s.loadPairedCreds()
	if err != nil {
		return s.Status(), err
	}
	_, err = s.lan.SendTo(ctx, c, MTypeSet, map[string]any{
		"item":  "host",
		"value": map[string]any{"name": name},
	}, mac)
	if err != nil {
		if !s.recordLANError(gen, err, time.Now()) {
			return s.Status(), ErrNotPaired
		}
		return s.Status(), err
	}
	if !s.recordLANSuccess(gen, time.Now()) {
		return s.Status(), ErrNotPaired
	}
	return s.Status(), nil
}

// SetHostDNS sets the Firewalla local DNS hostname (customizeDomainName) for mac.
// Empty hostname clears the override.
func (s *Service) SetHostDNS(ctx context.Context, mac, hostname string) (Status, error) {
	mac, err := ParseMAC(mac)
	if err != nil {
		return s.Status(), err
	}
	hostname, err = NormalizeHostDNS(hostname)
	if err != nil {
		return s.Status(), err
	}
	c, gen, _, err := s.loadPairedCreds()
	if err != nil {
		return s.Status(), err
	}
	_, err = s.lan.SendTo(ctx, c, MTypeSet, map[string]any{
		"item":  "hostDomain",
		"value": map[string]any{"customizeDomainName": hostname},
	}, mac)
	if err != nil {
		if !s.recordLANError(gen, err, time.Now()) {
			return s.Status(), ErrNotPaired
		}
		return s.Status(), err
	}
	if !s.recordLANSuccess(gen, time.Now()) {
		return s.Status(), ErrNotPaired
	}
	return s.Status(), nil
}

// Ping verifies LAN-only control (never cloud).
func (s *Service) Ping(ctx context.Context) (Status, error) {
	c, gen, _, err := s.loadPairedCreds()
	if err != nil {
		return s.Status(), err
	}
	// Fail fast: Test connection should surface errors immediately.
	// Pair still uses PingInitReady for post-join box init.
	if err := s.lan.PingInit(ctx, c); err != nil {
		if !s.recordLANError(gen, err, time.Now()) {
			return s.Status(), ErrNotPaired
		}
		return s.Status(), err
	}
	if !s.recordLANSuccess(gen, time.Now()) {
		return s.Status(), ErrNotPaired
	}
	return s.Status(), nil
}

// RefreshRules fetches fw-app init, parses Rules + observatory, and updates both caches.
// Always refreshes (ignores InitCache TTL) so Rules mutations see fresh box state.
func (s *Service) RefreshRules(ctx context.Context) (RulesSnapshot, error) {
	return s.fetchAndApplyInitRules(ctx)
}

// RulesSnapshot returns the cached Rules read model. ok is false when empty or never refreshed.
// Falls back to a persisted SQLite snapshot so restarts don't require a full LAN init.
func (s *Service) RulesSnapshot() (RulesSnapshot, time.Time, bool) {
	if snap, at, ok := s.rules.Get(); ok {
		return snap, at, true
	}
	return s.hydrateRulesCacheFromStore()
}

func (s *Service) fetchInit(ctx context.Context, creds Creds) (json.RawMessage, error) {
	if s.fetchInitFn != nil {
		return s.fetchInitFn(ctx, creds)
	}
	return s.lan.FetchInit(ctx, creds)
}

// RunSpeedtest runs an internet speedtest on the given WAN via LAN only.
func (s *Service) RunSpeedtest(ctx context.Context, wanUUID, serverID string) (SpeedtestResult, Status, error) {
	var zero SpeedtestResult
	c, gen, _, err := s.loadPairedCreds()
	if err != nil {
		return zero, s.Status(), err
	}
	res, err := s.lan.RunSpeedtest(ctx, c, wanUUID, serverID)
	if err != nil {
		if errorsIsLocal(err) {
			s.recordLANError(gen, err, time.Now())
		}
		return zero, s.Status(), err
	}
	if !s.recordLANSuccess(gen, time.Now()) {
		return zero, s.Status(), ErrNotPaired
	}
	return res, s.Status(), nil
}

// SpeedtestJob is an async LAN speedtest (avoids reverse-proxy timeouts on long POSTs).
type SpeedtestJob struct {
	ID        string           `json:"id"`
	State     string           `json:"state"` // queued|running|done|error
	WanUUID   string           `json:"wan_uuid,omitempty"`
	ServerID  string           `json:"server_id,omitempty"`
	Result    *SpeedtestResult `json:"result,omitempty"`
	Error     string           `json:"error,omitempty"`
	updatedAt time.Time        // for TTL / eviction; not exported
}

const (
	speedJobTTL = 30 * time.Minute
	speedJobMax = 32
)

// pruneSpeedJobsLocked drops finished jobs past TTL and caps map size. Caller holds s.mu.
func (s *Service) pruneSpeedJobsLocked(now time.Time) {
	if s.speedJobs == nil {
		return
	}
	for id, j := range s.speedJobs {
		if j == nil {
			delete(s.speedJobs, id)
			continue
		}
		if j.State == "done" || j.State == "error" {
			if j.updatedAt.IsZero() || now.Sub(j.updatedAt) > speedJobTTL {
				delete(s.speedJobs, id)
			}
		}
	}
	for len(s.speedJobs) > speedJobMax {
		var oldestID string
		var oldest time.Time
		for id, j := range s.speedJobs {
			if j == nil || j.State == "queued" || j.State == "running" {
				continue
			}
			t := j.updatedAt
			if t.IsZero() {
				t = now.Add(-speedJobTTL)
			}
			if oldestID == "" || t.Before(oldest) {
				oldestID = id
				oldest = t
			}
		}
		if oldestID == "" {
			break
		}
		delete(s.speedJobs, oldestID)
	}
}

// StartSpeedtest queues a background speedtest and returns immediately.
func (s *Service) StartSpeedtest(wanUUID, serverID string) (SpeedtestJob, Status, error) {
	var zero SpeedtestJob
	c, gen, pairCtx, err := s.loadPairedCreds()
	if err != nil {
		return zero, s.Status(), err
	}
	wanUUID = strings.TrimSpace(wanUUID)
	if wanUUID == "" {
		return zero, s.Status(), fmt.Errorf("wan_uuid required")
	}
	serverID = strings.TrimSpace(serverID)

	id := RandomID()
	now := time.Now()
	job := SpeedtestJob{ID: id, State: "queued", WanUUID: wanUUID, ServerID: serverID, updatedAt: now}
	// Keep the response independent of the job mutated by the worker.
	queuedResponse := job
	s.mu.Lock()
	if s.pairGeneration != gen {
		s.mu.Unlock()
		return zero, s.Status(), ErrNotPaired
	}
	if s.speedJobs == nil {
		s.speedJobs = map[string]*SpeedtestJob{}
	}
	s.pruneSpeedJobsLocked(now)
	s.speedJobs[id] = &job
	queued := s.OnSpeedtestQueued
	s.mu.Unlock()
	if queued != nil {
		queued(id)
	}

	go func(creds Creds, generation uint64, parentCtx context.Context, jobID, wan, server string) {
		s.mu.Lock()
		if s.pairGeneration != generation {
			s.mu.Unlock()
			return
		}
		if j := s.speedJobs[jobID]; j != nil {
			j.State = "running"
			j.updatedAt = time.Now()
		}
		s.mu.Unlock()

		ctx, cancel := context.WithTimeout(parentCtx, 3*time.Minute)
		defer cancel()
		res, err := s.lan.RunSpeedtest(ctx, creds, wan, server)
		if err != nil {
			var done SpeedtestJob
			s.mu.Lock()
			if s.pairGeneration != generation {
				s.mu.Unlock()
				return
			}
			j := s.speedJobs[jobID]
			if j != nil {
				j.State = "error"
				j.Error = err.Error()
				j.updatedAt = time.Now()
				done = *j
			}
			if errorsIsLocal(err) {
				s.recordLANErrorLocked(generation, err, time.Now())
			}
			cb := s.OnSpeedtestDone
			s.mu.Unlock()
			if j != nil && cb != nil {
				cb(done)
			}
			return
		}

		if parentCtx.Err() != nil {
			return
		}
		s.indexAfterRun(parentCtx, creds, &res, server)

		var done SpeedtestJob
		s.mu.Lock()
		if s.pairGeneration != generation {
			s.mu.Unlock()
			return
		}
		j := s.speedJobs[jobID]
		if j != nil {
			cp := res
			j.State = "done"
			j.Result = &cp
			j.updatedAt = time.Now()
			done = *j
		}
		s.recordLANSuccessLocked(generation, time.Now())
		cb := s.OnSpeedtestDone
		s.mu.Unlock()
		if j != nil && cb != nil {
			cb(done)
		}
	}(c, gen, pairCtx, id, wanUUID, serverID)

	return queuedResponse, s.Status(), nil
}

// SyncSpeedtestHistory pulls get internetSpeedtestResults and indexes server metadata.
func (s *Service) SyncSpeedtestHistory(ctx context.Context) (n int, st Status, err error) {
	c, gen, _, err := s.loadPairedCreds()
	if err != nil {
		return 0, s.Status(), err
	}
	begin := time.Now().Add(-90 * 24 * time.Hour).Unix()
	hist, err := s.lan.GetSpeedtestResults(ctx, c, begin)
	if err != nil {
		if errorsIsLocal(err) {
			s.recordLANError(gen, err, time.Now())
		}
		return 0, s.Status(), err
	}
	s.enrichResults(ctx, hist)
	s.mu.Lock()
	if !s.recordLANSuccessLocked(gen, time.Now()) {
		s.mu.Unlock()
		return 0, s.Status(), ErrNotPaired
	}
	index := s.IndexSpeedtest
	s.mu.Unlock()
	if index != nil && len(hist) > 0 {
		index(hist)
	}
	return len(hist), s.Status(), nil
}

// indexAfterRun writes the cmd result, then reconciles from get internetSpeedtestResults.
func (s *Service) indexAfterRun(parentCtx context.Context, creds Creds, run *SpeedtestResult, requestedServerID string) {
	if run == nil {
		return
	}
	if run.ServerID == "" && requestedServerID != "" {
		run.ServerID = requestedServerID
	}
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(parentCtx, 45*time.Second)
	defer cancel()

	seed := []SpeedtestResult{*run}
	s.enrichResults(ctx, seed)
	*run = seed[0]

	s.mu.Lock()
	index := s.IndexSpeedtest
	s.mu.Unlock()
	if index == nil {
		return
	}
	batch := []SpeedtestResult{*run}
	begin := run.TS - 7*24*3600
	if begin < 0 {
		begin = 0
	}
	if hist, err := s.lan.GetSpeedtestResults(ctx, creds, begin); err == nil {
		s.enrichResults(ctx, hist)
		for _, h := range hist {
			if h.WanUUID == "" {
				h.WanUUID = run.WanUUID
			}
			batch = append(batch, h)
		}
	}
	index(batch)
}

func (s *Service) enrichResults(ctx context.Context, results []SpeedtestResult) {
	need := false
	for i := range results {
		if results[i].ServerID != "" && results[i].Server == "" {
			need = true
			break
		}
	}
	if !need {
		return
	}
	servers, err := FetchOoklaServers(ctx, 50)
	if err != nil || len(servers) == 0 {
		return
	}
	byID := map[string]OoklaServer{}
	for _, srv := range servers {
		byID[srv.ID] = srv
	}
	for i := range results {
		r := &results[i]
		if r.Server != "" || r.ServerID == "" {
			continue
		}
		if srv, ok := byID[r.ServerID]; ok {
			r.Server = srv.Sponsor
			if r.Location == "" {
				r.Location = srv.Name
			}
		}
	}
}

// SpeedtestJobStatus returns a job snapshot.
func (s *Service) SpeedtestJobStatus(id string) (SpeedtestJob, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneSpeedJobsLocked(time.Now())
	j := s.speedJobs[id]
	if j == nil {
		return SpeedtestJob{}, false
	}
	out := *j
	if j.Result != nil {
		cp := *j.Result
		out.Result = &cp
	}
	return out, true
}

func errorsIsLocal(err error) bool {
	return err != nil && (errors.Is(err, ErrLocalUnreach) || strings.Contains(strings.ToLower(err.Error()), "unreachable"))
}

// Unpair wipes local credentials.
func (s *Service) Unpair() error {
	if !s.secretsReady() {
		return fmt.Errorf("FIREPROXY_SECRETS_KEY required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.vault.Clear(); err != nil {
		return err
	}
	s.pairGeneration++
	s.resetPairCtxLocked(false)
	s.rules.Clear()
	s.obsCache.Clear()
	s.features.Clear()
	s.preferInitUntil = time.Time{}
	s.clearPersistedRulesCache()
	s.clearPersistedObservatoryCache()
	s.lastPingOK = false
	s.lastPingAt = time.Time{}
	s.lastErr = ""
	s.state = "unpaired"
	return nil
}

// MarkPreferInit makes observatory facades prefer fw-app init until now+d.
func (s *Service) MarkPreferInit(d time.Duration) {
	if s == nil || d <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.preferInitUntil = time.Now().UTC().Add(d)
}

// PreferInit reports whether observatory should serve init over fresh agent data.
func (s *Service) PreferInit() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.preferInitUntil.IsZero() && time.Now().UTC().Before(s.preferInitUntil)
}

// PreferInitUntil returns the deadline for PreferInit (UTC zero if inactive).
func (s *Service) PreferInitUntil() time.Time {
	if s == nil {
		return time.Time{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.preferInitUntil
}

// SetPairFn overrides cloud pairing (tests).
func (s *Service) SetPairFn(fn func(ctx context.Context, req PairRequest) (Creds, error)) {
	s.pairFn = fn
}

// SetFetchInit overrides LAN init fetch (tests).
func (s *Service) SetFetchInit(fn func(ctx context.Context, creds Creds) (json.RawMessage, error)) {
	s.fetchInitFn = fn
}

// SetLAN overrides the LAN client (tests).
func (s *Service) SetLAN(lan *LANClient) {
	s.lan = lan
}

// SetSendFn overrides LAN SendTo (tests).
func (s *Service) SetSendFn(fn func(ctx context.Context, creds Creds, mtype string, data map[string]any, target string) (json.RawMessage, error)) {
	s.sendFn = fn
}

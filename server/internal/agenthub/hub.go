package agenthub

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"fireproxy/pkg/agentws"
	"fireproxy/pkg/flowread"
	"fireproxy/server/internal/agentpkg"
	"fireproxy/server/internal/auth"
	"fireproxy/server/internal/loghub"
	"fireproxy/server/internal/store"

	"github.com/gorilla/websocket"
)

const fetchWait = 12 * time.Second
const catalogWait = 90 * time.Second

// AgentInfo is last-known agent presence.
type AgentInfo struct {
	AlarmArchiveV1        bool   `json:"alarm_archive_v1,omitempty"`
	CatalogCorrelationV1  bool   `json:"catalog_correlation_v1,omitempty"`
	LogFetchCorrelationV1 bool   `json:"log_fetch_correlation_v1,omitempty"`
	EventSourceIdentityV1 bool   `json:"event_source_identity_v1,omitempty"`
	ScanSourceIdentityV1  bool   `json:"scan_source_identity_v1,omitempty"`
	SourceIdentityV1      bool   `json:"source_identity_v1,omitempty"`
	EventSnapshotV1       bool   `json:"event_snapshot_v1,omitempty"`
	ScanTasksV1           bool   `json:"scan_tasks_v1,omitempty"`
	FlowSnapshotV1        bool   `json:"flow_snapshot_v1,omitempty"`
	Online                bool   `json:"online"`
	Host                  string `json:"host,omitempty"`
	Version               string `json:"version,omitempty"`
	SelfUpdate            bool   `json:"self_update,omitempty"`
	Arch                  string `json:"arch,omitempty"`
	SHA256                string `json:"sha256,omitempty"`
	LastSeen              int64  `json:"last_seen,omitempty"`
}

// Hub manages one agent WebSocket and log ingest.
type Hub struct {
	alarmArchiveMu      sync.Mutex
	alarmArchivePending *alarmArchivePending
	Auth                auth.AgentVerifier
	Persist             *store.Persist
	Package             *agentpkg.Package
	// PublicOrigin is AUTH_PUBLIC_ORIGIN for WebSocket CheckOrigin.
	PublicOrigin string
	// PublicBase resolves the URL prefix for agent.update downloads.
	PublicBase func() string
	// UI is optional Live fan-out to browsers.
	UI *loghub.Hub
	// LogRetentionDays resolves seed window for fetch/live (default 7).
	LogRetentionDays func() int

	mu         sync.Mutex
	conn       *websocket.Conn
	liveConn   *websocket.Conn // live start requested on this exact agent connection
	online     bool
	helloReady bool // false in ConnectedPreHello until TypeHello is processed
	info       AgentInfo

	fetchMu   sync.Mutex
	fetchWait *fetchPending

	catalogMu             sync.Mutex
	catalogWait           chan string
	catalogConn           *websocket.Conn
	catalogRequestID      string
	flowMu                sync.Mutex
	flowPending           *flowPending
	eventMu               sync.Mutex
	eventPending          *eventPending
	scanTasksMu           sync.Mutex
	scanTasksPending      *scanTasksPending
	sourceIdentityMu      sync.Mutex
	sourceIdentityPending *sourceIdentityPending
	connectionGeneration  uint64
}

type fetchResult struct {
	status  string
	dropped int
}
type fetchPending struct {
	conn       *websocket.Conn
	id         string
	correlated bool
	reply      chan fetchResult
}

func (h *Hub) Online() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.online
}

// Ready reports whether an agent connection is online and has completed its Hello handshake.
func (h *Hub) Ready() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.online && h.helloReady
}

// SetOnline marks agent presence (hermetic tests / control). Does not open a socket.
func (h *Hub) SetOnline(v bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.online = v
	h.helloReady = v
	h.info.Online = v
	if v {
		h.info.LastSeen = time.Now().Unix()
	}
}

func (h *Hub) Info() AgentInfo {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := h.info
	out.Online = h.online
	return out
}

func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	if h.Auth == nil || !h.Auth.AuthorizeAgent(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	upgrader := websocket.Upgrader{
		CheckOrigin: auth.CheckOriginSameHost(h.PublicOrigin),
	}
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	h.mu.Lock()
	oldConn := h.conn
	h.conn = c
	h.liveConn = nil
	h.helloReady = false
	h.connectionGeneration++
	h.info.Host = ""
	h.info.FlowSnapshotV1 = false
	h.info.CatalogCorrelationV1 = false
	h.info.LogFetchCorrelationV1 = false
	h.info.EventSourceIdentityV1 = false
	h.info.ScanSourceIdentityV1 = false
	h.info.SourceIdentityV1 = false
	h.info.EventSnapshotV1 = false
	h.info.ScanTasksV1 = false
	h.info.AlarmArchiveV1 = false
	c.SetReadLimit(flowread.MaxTransportBytes)
	h.online = true
	h.info.Online = true
	h.info.LastSeen = time.Now().Unix()
	h.mu.Unlock()
	if oldConn != nil {
		_ = oldConn.Close()
		h.failAllPending(oldConn)
	}
	h.liveStatus(c, false, "agent_reconnecting")

	defer func() {
		h.mu.Lock()
		cleared := false
		if h.conn == c {
			h.conn = nil
			h.liveConn = nil
			h.online = false
			h.helloReady = false
			h.info.Online = false
			cleared = true
		}
		h.mu.Unlock()
		if cleared {
			h.liveStatus(nil, false, "agent_offline")
		}
		if cleared && h.Persist != nil {
			_ = h.Persist.SetAgentLastOfflineTS(time.Now().Unix())
		}
		_ = c.Close()
		h.failAllPending(c)
	}()

	for {
		_, data, err := c.ReadMessage()
		if err != nil {
			return
		}
		var env agentws.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			continue
		}
		switch env.Type {
		case agentws.TypeSourceIdentityResult:
			if env.SourceIdentityResult != nil {
				h.acceptSourceIdentity(c, env.SourceIdentityResult)
			}
		case agentws.TypeEventResult:
			if env.EventResult != nil {
				h.acceptEvent(c, env.EventResult)
			}
		case agentws.TypeAlarmArchiveResult:
			if env.AlarmArchiveResult != nil {
				h.acceptAlarmArchive(c, env.AlarmArchiveResult)
			}
		case agentws.TypeScanTasksResult:
			if env.ScanTasksResult != nil {
				h.acceptScanTasks(c, env.ScanTasksResult)
			}
		case agentws.TypeFlowResult:
			if env.FlowResult != nil {
				h.acceptFlow(c, env.FlowResult)
			}
		case agentws.TypeHello:
			h.onHello(c, env.Hello)
		case agentws.TypeHeartbeat:
			h.mu.Lock()
			h.info.LastSeen = time.Now().Unix()
			h.mu.Unlock()
		case agentws.TypeLogsBatch:
			h.mu.Lock()
			current := h.conn == c
			h.mu.Unlock()
			if !current {
				return
			}
			if env.LogsBatch == nil {
				continue
			}
			dropped := env.LogsBatch.Dropped
			if len(env.LogsBatch.Lines) > 0 {
				if h.Persist == nil {
					h.failFetch(c, "persistence_error")
					return
				}
				if err := h.Persist.InsertLogLines(env.LogsBatch.Lines); err != nil {
					// No ACK or live fan-out until the batch is durable. Closing
					// the session leaves agent cursors uncommitted for replay.
					h.failFetch(c, "persistence_error")
					return
				}
			}
			if err := h.ackLogs(c, env.LogsBatch.ID); err != nil {
				return
			}
			if h.UI != nil {
				h.UI.Broadcast(env.LogsBatch)
			}
			if env.LogsBatch.Done {
				h.completeFetch(c, env.LogsBatch.RequestID, "ok", dropped)
			}
		case agentws.TypeLogsStatus:
			if env.LogsStatus != nil && env.LogsStatus.Error == "fetch_failed" && len(env.LogsStatus.RequestID) == 32 {
				h.completeFetch(c, env.LogsStatus.RequestID, "fetch_failed", 0)
			}
		case agentws.TypeCatalogStatus:
			status := "ok"
			if env.CatalogStatus != nil && env.CatalogStatus.Error != "" {
				status = "catalog_error"
			}
			if env.CatalogStatus != nil {
				h.completeCatalog(c, env.CatalogStatus.RequestID, status)
			}
		case agentws.TypeAgentEvents:
			if env.AgentEvents == nil {
				continue
			}
			if h.Persist != nil {
				for _, ln := range env.AgentEvents.Lines {
					_ = h.Persist.InsertAgentEvent(store.AgentEvent{
						TS:     ln.TS,
						Kind:   ln.Kind,
						Detail: ln.Detail,
					})
				}
			}
			_ = h.write(agentws.Envelope{
				Type:           agentws.TypeAgentEventsAck,
				AgentEventsAck: &agentws.AgentEventsAck{ID: env.AgentEvents.ID},
			})
		}
	}
}

func (h *Hub) onHello(c *websocket.Conn, hello *agentws.Hello) {
	h.mu.Lock()
	if h.conn != c {
		h.mu.Unlock()
		return
	}
	h.helloReady = true
	h.info.FlowSnapshotV1 = hello != nil && hello.FlowSnapshotV1
	h.info.CatalogCorrelationV1 = hello != nil && hello.CatalogCorrelationV1
	h.info.LogFetchCorrelationV1 = hello != nil && hello.LogFetchCorrelationV1
	h.info.EventSourceIdentityV1 = hello != nil && hello.EventSnapshotV1 && hello.EventSourceIdentityV1
	h.info.ScanSourceIdentityV1 = hello != nil && hello.ScanTasksV1 && hello.ScanSourceIdentityV1
	h.info.SourceIdentityV1 = hello != nil && hello.SourceIdentityV1
	h.info.EventSnapshotV1 = hello != nil && hello.EventSnapshotV1
	h.info.ScanTasksV1 = hello != nil && hello.ScanTasksV1
	h.info.AlarmArchiveV1 = hello != nil && hello.AlarmArchiveV1
	h.info.LastSeen = time.Now().Unix()
	if hello != nil {
		h.info.Host = hello.Host
		h.info.Version = hello.Version
		h.info.SelfUpdate = hello.SelfUpdate
		h.info.Arch = hello.Arch
		h.info.SHA256 = strings.TrimSpace(strings.ToLower(hello.SHA256))
	}
	selfUpdate := h.info.SelfUpdate
	agentVer := h.info.Version
	agentSHA := h.info.SHA256
	arch := h.info.Arch
	h.mu.Unlock()

	h.resumeLive(c)
	h.recordHelloEvents(agentVer)

	if selfUpdate {
		h.MaybeAutoUpdate(agentVer, agentSHA, arch)
	}
}

func (h *Hub) recordHelloEvents(helloVer string) {
	if h.Persist == nil {
		return
	}
	now := time.Now().Unix()
	lastVer, _ := h.Persist.AgentLastVersion()
	offlineTS, _ := h.Persist.AgentLastOfflineTS()
	planned := DecideHelloEvents(lastVer, offlineTS, helloVer, now)
	// Persist version/offline clear before event rows so readers never see
	// "updated" while AgentLastVersion is still the old value.
	if helloVer != "" {
		_ = h.Persist.SetAgentLastVersion(helloVer)
	}
	_ = h.Persist.ClearAgentLastOfflineTS()
	for _, pe := range planned {
		_ = h.Persist.InsertAgentEvent(store.AgentEvent{
			TS:      now,
			Kind:    pe.Kind,
			Detail:  pe.Detail,
			FromVer: pe.FromVer,
			ToVer:   pe.ToVer,
		})
	}
}

// MaybeAutoUpdate sends agent.update when the packaged binary should replace the agent.
// Uses SHA when the agent reports one (so VERSION=dev rebuilds still update); else semver.
func (h *Hub) MaybeAutoUpdate(agentVer, agentSHA, arch string) {
	if h.Package == nil || h.Package.Missing() {
		return
	}
	bin, ok := h.Package.Bin(arch)
	if !ok {
		return
	}
	if !agentpkg.NeedsUpdate(h.Package.Version, agentVer, bin.SHA256, agentSHA) {
		return
	}
	_ = h.SendUpdate()
}

// SendUpdate pushes agent.update to the connected agent.
func (h *Hub) SendUpdate() error {
	if h.Package == nil || h.Package.Missing() {
		return errString("agent package missing")
	}
	base := ""
	if h.PublicBase != nil {
		base = strings.TrimRight(h.PublicBase(), "/")
	}
	if base == "" {
		return errString("public base URL required")
	}
	h.mu.Lock()
	arch := h.info.Arch
	h.mu.Unlock()
	bin, ok := h.Package.Bin(arch)
	if !ok {
		return errString("no agent binary for arch " + arch)
	}
	url := base + "/agent/fireproxy-agent"
	if bin.Arch != "" {
		url += "?arch=" + bin.Arch
	}
	return h.write(agentws.Envelope{
		Type: agentws.TypeAgentUpdate,
		AgentUpdate: &agentws.AgentUpdate{
			Version: h.Package.Version,
			URL:     url,
			SHA256:  bin.SHA256,
		},
	})
}

// RequestCatalogPush asks the agent to collect and POST catalog, then waits for catalog.status.
func (h *Hub) RequestCatalogPush(ctx context.Context) string {
	if ctx.Err() != nil {
		return "timeout"
	}
	if !h.Online() {
		return "agent_offline"
	}
	h.catalogMu.Lock()
	if h.catalogWait != nil {
		h.catalogMu.Unlock()
		return "busy"
	}
	h.mu.Lock()
	conn, correlated := h.conn, h.info.CatalogCorrelationV1
	h.mu.Unlock()
	if conn == nil {
		h.catalogMu.Unlock()
		return "agent_offline"
	}
	ch := make(chan string, 1)
	h.catalogWait = ch
	h.catalogConn = conn
	request := agentws.CatalogPush{}
	if correlated {
		nonce := make([]byte, 16)
		if _, err := rand.Read(nonce); err != nil {
			h.catalogWait = nil
			h.catalogConn = nil
			h.catalogMu.Unlock()
			return "agent_offline"
		}
		request.RequestID = hex.EncodeToString(nonce)
	}
	h.catalogRequestID = request.RequestID
	h.catalogMu.Unlock()
	// Clear our waiter on any exit. Without this, a timeout would leave
	// catalogWait non-nil and permanently reject later requests as "busy".
	defer func() {
		h.catalogMu.Lock()
		if h.catalogWait == ch {
			h.catalogWait = nil
			h.catalogConn = nil
			h.catalogRequestID = ""
		}
		h.catalogMu.Unlock()
	}()

	if ctx.Err() != nil {
		return "timeout"
	}
	frame, _ := json.Marshal(agentws.Envelope{Type: agentws.TypeCatalogPush, CatalogPush: &request})
	h.mu.Lock()
	current := h.conn == conn && h.online
	var writeErr error
	if current {
		_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
		writeErr = conn.WriteMessage(websocket.TextMessage, frame)
		_ = conn.SetWriteDeadline(time.Time{})
	}
	h.mu.Unlock()
	if !current || writeErr != nil {
		if writeErr != nil {
			_ = conn.Close()
		}
		return "agent_offline"
	}

	wait := catalogWait
	if dl, ok := ctx.Deadline(); ok {
		if d := time.Until(dl); d > 0 && d < wait {
			wait = d
		}
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return "timeout"
	case <-timer.C:
		return "timeout"
	case status := <-ch:
		return status
	}
}

func (h *Hub) RequestFetch(ctx context.Context) (status string, dropped int) {
	h.mu.Lock()
	conn, online, correlated := h.conn, h.online, h.info.LogFetchCorrelationV1
	h.mu.Unlock()
	if conn == nil || !online {
		return "agent_offline", 0
	}
	var id string
	if correlated {
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return "unavailable", 0
		}
		id = hex.EncodeToString(nonce[:])
	}
	h.fetchMu.Lock()
	if h.fetchWait != nil {
		h.fetchMu.Unlock()
		return "busy", 0
	}
	pending := &fetchPending{conn: conn, id: id, correlated: correlated, reply: make(chan fetchResult, 1)}
	h.fetchWait = pending
	h.fetchMu.Unlock()
	// Clear our waiter on any exit so a timeout can't wedge later requests.
	defer func() {
		h.fetchMu.Lock()
		if h.fetchWait == pending {
			h.fetchWait = nil
		}
		h.fetchMu.Unlock()
	}()

	h.mu.Lock()
	if h.conn != conn {
		h.mu.Unlock()
		return "agent_offline", 0
	}
	err := h.writeLiveLocked(conn, agentws.Envelope{
		Type:      agentws.TypeLogsFetch,
		LogsFetch: &agentws.LogsFetch{SinceDays: h.sinceDays(), RequestID: id},
	})
	h.mu.Unlock()
	if err != nil {
		return "agent_offline", 0
	}

	wait := fetchWait
	if dl, ok := ctx.Deadline(); ok {
		if d := time.Until(dl); d > 0 && d < wait {
			wait = d
		}
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return "timeout", 0
	case <-timer.C:
		return "timeout", 0
	case res := <-pending.reply:
		return res.status, res.dropped
	}
}

func (h *Hub) sinceDays() int {
	if h.LogRetentionDays != nil {
		if d := h.LogRetentionDays(); d > 0 {
			return d
		}
	}
	if h.Persist != nil {
		if d := h.Persist.LogRetentionDays(); d > 0 {
			return d
		}
	}
	return 7
}

func (h *Hub) write(env agentws.Envelope) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conn == nil {
		return errOffline
	}
	return h.writeLiveLocked(h.conn, env)
}

func (h *Hub) failAllPending(conn *websocket.Conn) {
	if conn == nil {
		return
	}
	h.failFlow(conn)
	h.failEvent(conn)
	h.failScanTasks(conn)
	h.failAlarmArchive(conn)
	h.failSourceIdentity(conn)
	h.failFetch(conn, "agent_offline")
	h.failCatalog(conn, "agent_offline")
}

func (h *Hub) completeFetch(conn *websocket.Conn, id, status string, dropped int) {
	h.fetchMu.Lock()
	pending := h.fetchWait
	if pending == nil || pending.conn != conn || pending.correlated && pending.id != id || !pending.correlated && status != "ok" {
		h.fetchMu.Unlock()
		return
	}
	h.fetchWait = nil
	h.fetchMu.Unlock()
	if status == "ok" && !pending.correlated {
		status = "uncertain"
	}
	select {
	case pending.reply <- fetchResult{status: status, dropped: dropped}:
	default:
	}
}

func (h *Hub) failFetch(conn *websocket.Conn, status string) {
	h.fetchMu.Lock()
	pending := h.fetchWait
	if pending == nil || pending.conn != conn {
		h.fetchMu.Unlock()
		return
	}
	h.fetchWait = nil
	h.fetchMu.Unlock()
	select {
	case pending.reply <- fetchResult{status: status}:
	default:
	}
}

func (h *Hub) completeCatalog(conn *websocket.Conn, id string, status string) {
	h.mu.Lock()
	current := h.conn == conn && h.online
	h.mu.Unlock()
	if !current {
		return
	}
	h.catalogMu.Lock()
	ch := h.catalogWait
	if conn == nil || h.catalogConn != conn || h.catalogRequestID != "" && h.catalogRequestID != id {
		h.catalogMu.Unlock()
		return
	}
	if h.catalogRequestID == "" {
		status = "uncertain"
	}
	h.catalogWait = nil
	h.catalogConn = nil
	h.catalogRequestID = ""
	h.catalogMu.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- status:
	default:
	}
}

func (h *Hub) failCatalog(conn *websocket.Conn, status string) {
	h.catalogMu.Lock()
	if conn == nil || h.catalogConn != conn {
		h.catalogMu.Unlock()
		return
	}
	ch := h.catalogWait
	h.catalogWait = nil
	h.catalogConn = nil
	h.catalogRequestID = ""
	h.catalogMu.Unlock()
	if ch != nil {
		select {
		case ch <- status:
		default:
		}
	}
}

var errOffline = errString("agent offline")

type errString string

func (e errString) Error() string { return string(e) }

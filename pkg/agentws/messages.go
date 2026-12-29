package agentws

import (
	"fireproxy/pkg/alarmarchive"
	"fireproxy/pkg/eventread"
	"fireproxy/pkg/flowread"
	"fireproxy/pkg/scantasks"
	"fireproxy/pkg/sourceidentity"
)

const (
	TypeSourceIdentityRead   = "source_identity.read"
	TypeSourceIdentityResult = "source_identity.result"
	TypeEventRead            = "events.read"
	TypeEventResult          = "events.result"
	TypeAlarmArchiveRead     = "alarm_archive.read"
	TypeAlarmArchiveResult   = "alarm_archive.result"
	TypeScanTasksRead        = "scan_tasks.read"
	TypeScanTasksResult      = "scan_tasks.result"
	TypeFlowRead             = "flows.read"
	TypeFlowResult           = "flows.result"
	TypeHello                = "hello"
	TypeHeartbeat            = "heartbeat"
	TypeConfig               = "config" // reserved
	TypeLogsFetch            = "logs.fetch"
	TypeLogsBatch            = "logs.batch"
	TypeLogsAck              = "logs.ack"
	TypeLogsStatus           = "logs.status"
	TypeLogsLiveStart        = "logs.live.start"
	TypeLogsLiveStop         = "logs.live.stop"
	TypeAgentUpdate          = "agent.update"
	TypeCatalogPush          = "catalog.push"
	TypeCatalogStatus        = "catalog.status"
	TypeAgentEvents          = "agent.events"
	TypeAgentEventsAck       = "agent.events.ack"
)

type Envelope struct {
	AlarmArchiveRead     *AlarmArchiveRead     `json:"alarm_archive_read,omitempty"`
	AlarmArchiveResult   *AlarmArchiveResult   `json:"alarm_archive_result,omitempty"`
	SourceIdentityRead   *SourceIdentityRead   `json:"source_identity_read,omitempty"`
	SourceIdentityResult *SourceIdentityResult `json:"source_identity_result,omitempty"`
	EventRead            *EventRead            `json:"event_read,omitempty"`
	EventResult          *EventResult          `json:"event_result,omitempty"`
	ScanTasksRead        *ScanTasksRead        `json:"scan_tasks_read,omitempty"`
	ScanTasksResult      *ScanTasksResult      `json:"scan_tasks_result,omitempty"`
	FlowRead             *FlowRead             `json:"flow_read,omitempty"`
	FlowResult           *FlowResult           `json:"flow_result,omitempty"`
	Type                 string                `json:"type"`
	Hello                *Hello                `json:"hello,omitempty"`
	LogsFetch            *LogsFetch            `json:"logs_fetch,omitempty"`
	LogsBatch            *LogsBatch            `json:"logs_batch,omitempty"`
	LogsAck              *LogsAck              `json:"logs_ack,omitempty"`
	LogsStatus           *LogsStatus           `json:"logs_status,omitempty"`
	LogsLiveStart        *LogsLiveStart        `json:"logs_live_start,omitempty"`
	AgentUpdate          *AgentUpdate          `json:"agent_update,omitempty"`
	CatalogPush          *CatalogPush          `json:"catalog_push,omitempty"`
	CatalogStatus        *CatalogStatus        `json:"catalog_status,omitempty"`
	AgentEvents          *AgentEventsBatch     `json:"agent_events,omitempty"`
	AgentEventsAck       *AgentEventsAck       `json:"agent_events_ack,omitempty"`
}

type Hello struct {
	AlarmArchiveV1        bool   `json:"alarm_archive_v1,omitempty"`
	CatalogCorrelationV1  bool   `json:"catalog_correlation_v1,omitempty"`
	LogFetchCorrelationV1 bool   `json:"log_fetch_correlation_v1,omitempty"`
	EventSourceIdentityV1 bool   `json:"event_source_identity_v1,omitempty"`
	ScanSourceIdentityV1  bool   `json:"scan_source_identity_v1,omitempty"`
	SourceIdentityV1      bool   `json:"source_identity_v1,omitempty"`
	EventSnapshotV1       bool   `json:"event_snapshot_v1,omitempty"`
	ScanTasksV1           bool   `json:"scan_tasks_v1,omitempty"`
	FlowSnapshotV1        bool   `json:"flow_snapshot_v1,omitempty"`
	Host                  string `json:"host,omitempty"`
	Version               string `json:"version,omitempty"`
	SelfUpdate            bool   `json:"self_update,omitempty"`
	Arch                  string `json:"arch,omitempty"`   // GOARCH: arm64 | amd64 (self-update binary selection)
	SHA256                string `json:"sha256,omitempty"` // running binary digest (dev builds / equal versions)
}

type SourceIdentityRead struct {
	ID string `json:"id"`
}
type SourceIdentityResult struct {
	ID       string                   `json:"id"`
	Snapshot *sourceidentity.Snapshot `json:"snapshot,omitempty"`
	Error    string                   `json:"error,omitempty"`
}

type EventRead struct {
	ID    string          `json:"id"`
	Query eventread.Query `json:"query"`
}
type EventResult struct {
	ID       string              `json:"id"`
	Snapshot *eventread.Snapshot `json:"snapshot,omitempty"`
	Error    string              `json:"error,omitempty"`
}
type AlarmArchiveRead struct {
	ID string `json:"id"`
}
type AlarmArchiveResult struct {
	ID       string                 `json:"id"`
	Snapshot *alarmarchive.Snapshot `json:"snapshot,omitempty"`
	Error    string                 `json:"error,omitempty"`
}

type ScanTasksRead struct {
	ID string `json:"id"`
}
type ScanTasksResult struct {
	ID       string              `json:"id"`
	Snapshot *scantasks.Snapshot `json:"snapshot,omitempty"`
	Error    string              `json:"error,omitempty"`
}

type AgentUpdate struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
}

type CatalogPush struct {
	RequestID string `json:"request_id,omitempty"`
}

type CatalogStatus struct {
	RequestID string `json:"request_id,omitempty"`
	Error     string `json:"error,omitempty"`
}

type LogsFetch struct {
	SinceDays int    `json:"since_days,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

type LogsLiveStart struct {
	SinceDays int `json:"since_days,omitempty"`
}

type LogLine struct {
	EventID  string `json:"event_id,omitempty"`
	TS       int64  `json:"ts"`
	Source   string `json:"source"` // unbound|dnsmasq|firerouter
	Severity string `json:"severity,omitempty"`
	Line     string `json:"line"`
}

type LogsBatch struct {
	ID        string    `json:"id"`
	RequestID string    `json:"request_id,omitempty"`
	Lines     []LogLine `json:"lines"`
	Dropped   int       `json:"dropped,omitempty"`
	Done      bool      `json:"done"` // last batch of this invocation; false for live stream chunks
}

type LogsAck struct {
	ID string `json:"id"`
}

type LogsStatus struct {
	Dropped   int    `json:"dropped,omitempty"`
	Error     string `json:"error,omitempty"`
	Live      bool   `json:"live,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

type AgentEventLine struct {
	TS     int64  `json:"ts"`
	Kind   string `json:"kind"`
	Detail string `json:"detail,omitempty"`
}

type AgentEventsBatch struct {
	ID    string           `json:"id"`
	Lines []AgentEventLine `json:"lines"`
}

type AgentEventsAck struct {
	ID string `json:"id"`
}

// FlowRead accepts typed observation filters, never arbitrary Redis keys/commands.
type FlowRead struct {
	ID    string         `json:"id"`
	Query flowread.Query `json:"query"`
}
type FlowResult struct {
	ID       string             `json:"id"`
	Snapshot *flowread.Snapshot `json:"snapshot,omitempty"`
	Error    string             `json:"error,omitempty"`
}

package wsclient

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"fireproxy/agent/internal/agentevents"
	"fireproxy/agent/internal/svclogs"
	"fireproxy/agent/internal/update"
	"fireproxy/pkg/agentws"
	"fireproxy/pkg/alarmarchive"
	"fireproxy/pkg/eventread"
	"fireproxy/pkg/flowread"
	"fireproxy/pkg/scantasks"
	"fireproxy/pkg/sourceidentity"

	"github.com/gorilla/websocket"
)

// Client maintains the agent WebSocket session.
type Client struct {
	ReadAlarmArchive      func(context.Context) (alarmarchive.Snapshot, error)
	alarmArchiveMu        sync.Mutex
	alarmArchiveBusy      bool
	EventSourceIdentityV1 bool
	ScanSourceIdentityV1  bool
	ReadSourceIdentity    func(context.Context) (sourceidentity.Snapshot, error)
	sourceIdentityMu      sync.Mutex
	sourceIdentityBusy    bool
	ReadEvents            func(context.Context, eventread.Query) (eventread.Snapshot, error)
	eventMu               sync.Mutex
	eventBusy             bool
	ReadScanTasks         func(context.Context) (scantasks.Snapshot, error)
	scanTasksMu           sync.Mutex
	scanTasksBusy         bool
	ReadFlows             func(context.Context, flowread.Query) (flowread.Snapshot, error)
	flowMu                sync.Mutex
	flowBusy              bool
	URL                   string
	AgentToken            string
	Host                  string
	Version               string
	SelfUpdate            bool
	Collector             *svclogs.Collector
	Follow                *svclogs.Follow
	ReadJournalAnchor     func(context.Context) (string, error)
	OnUpdate              func(*agentws.AgentUpdate)
	OnCatalog             func() error
	Events                *agentevents.Store

	mu             sync.Mutex
	inflight       bool
	conn           *websocket.Conn
	acks           map[string]chan struct{}
	liveCtx        context.Context
	liveGeneration uint64
	liveStartMu    sync.Mutex

	// writeMu serializes conn.WriteMessage calls. gorilla/websocket permits at
	// most one concurrent writer, but the hello, heartbeat, log batches, agent
	// events, and catalog-status replies are all written from different
	// goroutines on the same conn.
	writeMu sync.Mutex
}

// Run reconnects forever until ctx is cancelled.
func (c *Client) Run(ctx context.Context) {
	c.acks = map[string]chan struct{}{}
	c.liveCtx = ctx
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		err := c.session(ctx)
		if c.Follow != nil {
			c.Follow.Stop()
		}
		if ctx.Err() != nil {
			return
		}
		log.Printf("fireproxy-agent: ws disconnected: %v; retry in %s", err, backoff)
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		if backoff < 30*time.Second {
			backoff *= 2
		}
	}
}

// HourlySync triggers a coalesced sync on the active connection (no-op if offline).
func (c *Client) HourlySync() {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return
	}
	if c.Follow != nil && c.Follow.Active() {
		return // live follow covers new lines
	}
	if err := c.syncOnce(conn, 0, ""); err != nil {
		log.Printf("fireproxy-agent: hourly log sync: %v", err)
	}
}

func (c *Client) syncOnce(conn *websocket.Conn, sinceDays int, requestID string) error {
	return c.syncOnceWhile(conn, sinceDays, requestID, nil)
}

// Catchup is bounded per round and per invocation. If the source remains busy,
// report incomplete and reconnect rather than claiming a finished seed.
const maxLogCatchupRounds = 32

func (c *Client) syncOnceWhile(conn *websocket.Conn, sinceDays int, requestID string, keepGoing func() bool) error {
	if requestID != "" {
		if len(requestID) != 32 {
			return fmt.Errorf("invalid log request identity")
		}
		if _, err := hex.DecodeString(requestID); err != nil {
			return fmt.Errorf("invalid log request identity")
		}
	}
	c.mu.Lock()
	if conn == nil || c.conn != conn {
		c.mu.Unlock()
		return fmt.Errorf("log connection changed")
	}
	if c.inflight {
		c.mu.Unlock()
		return fmt.Errorf("log sync already in progress")
	}
	if c.Follow != nil && c.Follow.Active() {
		c.mu.Unlock()
		return fmt.Errorf("live log follow is active")
	}
	c.inflight = true
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.inflight = false
		c.mu.Unlock()
	}()

	if c.Collector == nil || c.Collector.Store == nil {
		return fmt.Errorf("log collector unavailable")
	}
	if sinceDays > 0 {
		c.Collector.SinceDays = sinceDays
	}
	totalDropped := 0
	for round := 0; round < maxLogCatchupRounds; round++ {
		if keepGoing != nil && !keepGoing() {
			return context.Canceled
		}
		batches, pending, err := c.Collector.Collect(svclogs.MaxBatchesPerInvocation)
		if err != nil {
			return err
		}
		for _, b := range batches {
			b.RequestID = requestID
			totalDropped += b.Dropped
			// Completion is a separate marker after the acknowledged cursors
			// have been saved, so a save error cannot appear as success.
			b.Done = false
			if err := c.sendBatch(conn, b); err != nil {
				return err
			}
		}
		if err := c.applyLogCursors(conn, pending); err != nil {
			return err
		}
		if !pending.More {
			if keepGoing != nil && !keepGoing() {
				return context.Canceled
			}
			return c.sendBatch(conn, agentws.LogsBatch{Done: true, RequestID: requestID, Dropped: totalDropped})
		}
	}
	return fmt.Errorf("log catchup remains incomplete")
}

func (c *Client) session(ctx context.Context) error {
	hdr := http.Header{}
	if c.AgentToken != "" {
		hdr.Set("Authorization", "Bearer "+c.AgentToken)
		hdr.Set("X-API-Key", c.AgentToken)
	}
	conn, _, err := websocket.DefaultDialer.DialContext(ctx, c.URL, hdr)
	if err != nil {
		return err
	}
	defer conn.Close()

	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if c.conn == conn {
			c.conn = nil
		}
		c.mu.Unlock()
	}()

	ver := c.Version
	if ver == "" {
		ver = "0.0.0"
	}
	_ = c.writeEnv(conn, agentws.Envelope{
		Type: agentws.TypeHello,
		Hello: &agentws.Hello{
			LogFetchCorrelationV1: true,
			CatalogCorrelationV1:  true,
			EventSourceIdentityV1: c.ReadEvents != nil && c.EventSourceIdentityV1,
			ScanSourceIdentityV1:  c.ReadScanTasks != nil && c.ScanSourceIdentityV1,
			SourceIdentityV1:      c.ReadSourceIdentity != nil,
			FlowSnapshotV1:        c.ReadFlows != nil,
			EventSnapshotV1:       c.ReadEvents != nil,
			ScanTasksV1:           c.ReadScanTasks != nil,
			AlarmArchiveV1:        c.ReadAlarmArchive != nil,
			Host:                  c.Host,
			Version:               ver,
			SelfUpdate:            c.SelfUpdate,
			Arch:                  runtime.GOARCH,
			SHA256:                update.SelfSHA256(),
		},
	})
	go c.flushAgentEvents(conn)

	heartbeat := time.NewTicker(45 * time.Second)
	defer heartbeat.Stop()

	errCh := make(chan error, 1)
	go func() {
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				errCh <- err
				return
			}
			var env agentws.Envelope
			if err := json.Unmarshal(data, &env); err != nil {
				continue
			}
			switch env.Type {
			case agentws.TypeSourceIdentityRead:
				if env.SourceIdentityRead != nil {
					go c.readSourceIdentity(ctx, conn, *env.SourceIdentityRead)
				}
			case agentws.TypeEventRead:
				if env.EventRead != nil {
					go c.readEvents(ctx, conn, *env.EventRead)
				}
			case agentws.TypeAlarmArchiveRead:
				if env.AlarmArchiveRead != nil {
					go c.readAlarmArchive(ctx, conn, *env.AlarmArchiveRead)
				}
			case agentws.TypeScanTasksRead:
				if env.ScanTasksRead != nil {
					go c.readScanTasks(ctx, conn, *env.ScanTasksRead)
				}
			case agentws.TypeFlowRead:
				if env.FlowRead != nil {
					go c.readFlows(ctx, conn, *env.FlowRead)
				}
			case agentws.TypeLogsFetch:
				since := 0
				requestID := ""
				if env.LogsFetch != nil {
					since = env.LogsFetch.SinceDays
					requestID = env.LogsFetch.RequestID
				}
				go func(days int, id string) {
					if err := c.syncOnce(conn, days, id); err != nil {
						log.Printf("fireproxy-agent: logs fetch: %v", err)
						if id != "" {
							_ = c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeLogsStatus, LogsStatus: &agentws.LogsStatus{Error: "fetch_failed", RequestID: id}})
						}
					}
				}(since, requestID)
			case agentws.TypeLogsLiveStart:
				since := 0
				if env.LogsLiveStart != nil {
					since = env.LogsLiveStart.SinceDays
				}
				c.mu.Lock()
				c.liveGeneration++
				generation := c.liveGeneration
				c.mu.Unlock()
				go c.startLive(conn, since, generation)
			case agentws.TypeLogsLiveStop:
				c.mu.Lock()
				c.liveGeneration++
				c.mu.Unlock()
				if c.Follow != nil {
					c.Follow.Stop()
					log.Printf("fireproxy-agent: live logs stopped")
				}
			case agentws.TypeLogsAck:
				if env.LogsAck == nil {
					continue
				}
				c.acceptLogsAck(conn, env.LogsAck.ID)
			case agentws.TypeAgentEventsAck:
				if env.AgentEventsAck == nil {
					continue
				}
				c.acceptAgentEventsAck(conn, env.AgentEventsAck.ID)
			case agentws.TypeAgentUpdate:
				if !c.SelfUpdate || env.AgentUpdate == nil {
					continue
				}
				go func(u *agentws.AgentUpdate) {
					if c.OnUpdate != nil {
						c.OnUpdate(u)
					}
				}(env.AgentUpdate)
			case agentws.TypeCatalogPush:
				request := agentws.CatalogPush{}
				if env.CatalogPush != nil {
					request = *env.CatalogPush
				}
				go c.runCatalog(conn, request)
			}
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-errCh:
			return err
		case <-heartbeat.C:
			_ = c.writeEnv(conn, agentws.Envelope{Type: agentws.TypeHeartbeat})
		}
	}
}

func (c *Client) startLive(conn *websocket.Conn, sinceDays int, generation uint64) {
	c.liveStartMu.Lock()
	defer c.liveStartMu.Unlock()
	c.mu.Lock()
	current := c.conn == conn && c.liveGeneration == generation
	c.mu.Unlock()
	if !current {
		return
	}
	if c.Follow != nil {
		c.Follow.Stop()
	}
	c.mu.Lock()
	current = c.conn == conn && c.liveGeneration == generation
	c.mu.Unlock()
	if !current {
		return
	}
	// Capture a global source position before catchup. Follow replays from that
	// position, covering the transition without relying on wall-clock order.
	if c.ReadJournalAnchor == nil {
		_ = conn.Close()
		return
	}
	parent := c.liveCtx
	if parent == nil {
		parent = context.Background()
	}
	anchor, err := c.ReadJournalAnchor(parent)
	if err != nil {
		log.Printf("fireproxy-agent: live journal anchor unavailable")
		c.mu.Lock()
		current = c.conn == conn && c.liveGeneration == generation
		c.mu.Unlock()
		if current {
			_ = conn.Close()
		}
		return
	}
	// Seed catch-up before follow.
	if err := c.syncOnceWhile(conn, sinceDays, "", func() bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.conn == conn && c.liveGeneration == generation
	}); err != nil {
		log.Printf("fireproxy-agent: live seed: %v", err)
		c.mu.Lock()
		current = c.conn == conn && c.liveGeneration == generation
		c.mu.Unlock()
		if current {
			_ = conn.Close()
		}
		return
	}
	if c.Follow == nil {
		return
	}
	c.mu.Lock()
	current = c.conn == conn && c.liveGeneration == generation
	c.mu.Unlock()
	if !current {
		return
	}
	sink := func(ctx context.Context, b agentws.LogsBatch) error {
		c.mu.Lock()
		active := c.conn
		c.mu.Unlock()
		if active != conn {
			return fmt.Errorf("conn changed")
		}
		err := c.sendBatchContext(ctx, conn, b)
		if err != nil && !errors.Is(err, context.Canceled) {
			_ = conn.Close()
		}
		return err
	}
	commit := func(offset int64, identity string) error {
		err := c.applyLiveACLCursor(conn, offset, identity)
		if err != nil {
			_ = conn.Close()
		}
		return err
	}
	c.mu.Lock()
	current = c.conn == conn && c.liveGeneration == generation
	busy := c.inflight
	if current && !busy {
		c.Follow.StartDeliveryAfter(parent, anchor, sink, commit, func(error) { _ = conn.Close() })
	}
	c.mu.Unlock()
	if current && busy {
		_ = conn.Close()
		return
	}
	log.Printf("fireproxy-agent: live logs started")
}

func (c *Client) flushAgentEvents(conn *websocket.Conn) {
	if c.Events == nil {
		return
	}
	lines, err := c.Events.Pending()
	if err != nil || len(lines) == 0 {
		return
	}
	id := fmt.Sprintf("ae-%d", time.Now().UnixNano())
	ch := make(chan struct{}, 1)
	c.mu.Lock()
	c.acks[id] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.acks, id)
		c.mu.Unlock()
	}()
	if err := c.writeEnv(conn, agentws.Envelope{
		Type: agentws.TypeAgentEvents,
		AgentEvents: &agentws.AgentEventsBatch{
			ID:    id,
			Lines: lines,
		},
	}); err != nil {
		return
	}
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	select {
	case <-ch:
		_ = c.Events.Drop(len(lines))
	case <-timer.C:
	}
}

func (c *Client) writeEnv(conn *websocket.Conn, env agentws.Envelope) error {
	b, err := json.Marshal(env)
	if err != nil {
		return err
	}
	// Serialize the frame write only; ack waits happen outside this lock so a
	// slow batch never blocks heartbeats.
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	frameLimit := 0
	switch env.Type {
	case agentws.TypeLogsBatch:
		frameLimit = flowread.MaxTransportBytes
	case agentws.TypeCatalogStatus:
		frameLimit = sourceidentity.MaxTransportBytes
	case agentws.TypeSourceIdentityResult:
		frameLimit = sourceidentity.MaxTransportBytes
	case agentws.TypeFlowResult:
		frameLimit = flowread.MaxTransportBytes
	case agentws.TypeEventResult:
		frameLimit = eventread.MaxTransportBytes + 4096
	case agentws.TypeAlarmArchiveResult:
		frameLimit = 256 * 1024
	case agentws.TypeScanTasksResult:
		frameLimit = scantasks.MaxTransportBytes
	}
	if frameLimit > 0 {
		if len(b) > frameLimit {
			return fmt.Errorf("snapshot reply too large")
		}
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		defer conn.SetWriteDeadline(time.Time{})
	}
	return conn.WriteMessage(websocket.TextMessage, b)
}

// JournalCtlRunner implements svclogs.JournalRunner via journalctl.
func journalCtlArgs(unit, afterCursor string, sinceDays, limit int) []string {
	// Without -n, journalctl starts at the oldest matching entry on older as
	// well as newer systemd releases. The runner bounds the stream itself.
	args := []string{"-u", unit, "--no-pager", "-o", "json"}
	if afterCursor != "" && afterCursor != svclogs.CursorNow {
		args = append(args, "--after-cursor", afterCursor)
	} else {
		if sinceDays <= 0 {
			sinceDays = svclogs.DefaultSeedDays
		}
		args = append(args, "--since", fmt.Sprintf("%d days ago", sinceDays))
	}
	return args
}
func JournalCtlRunner(unit, afterCursor string, sinceDays, limit int) (stdout string, newCursor string, err error) {
	args := journalCtlArgs(unit, afterCursor, sinceDays, limit)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "journalctl", args...)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", afterCursor, err
	}
	if err := cmd.Start(); err != nil {
		return "", afterCursor, err
	}
	if limit <= 0 {
		limit = 200
	}
	stdout, newCursor, limited, scanErr := readJournalLines(pipe, limit)
	if limited {
		cancel()
	}
	waitErr := cmd.Wait()
	if !limited && (scanErr != nil || waitErr != nil || ctx.Err() != nil) {
		return "", afterCursor, fmt.Errorf("journal read failed")
	}
	if newCursor == "" {
		newCursor = afterCursor
	}
	return stdout, newCursor, nil
}

func readJournalLines(input io.Reader, limit int) (stdout, newCursor string, limited bool, err error) {
	var output strings.Builder
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	count := 0
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		output.WriteString(line)
		output.WriteByte('\n')
		var row struct {
			Cursor string `json:"__CURSOR"`
		}
		if json.Unmarshal([]byte(line), &row) == nil && row.Cursor != "" {
			newCursor = row.Cursor
		}
		count++
		if count >= limit {
			limited = true
			break
		}
	}
	return output.String(), newCursor, limited, scanner.Err()
}

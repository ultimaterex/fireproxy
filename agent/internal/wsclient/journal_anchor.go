package wsclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"
)

const maxJournalAnchorBytes = 1024 * 1024

// parseJournalAnchor accepts one bounded journal JSON row, or empty output
// when the journal has no entries. Raw source cursors never enter logs or wire.
func parseJournalAnchor(raw []byte) (string, error) {
	if len(raw) > maxJournalAnchorBytes {
		return "", errors.New("journal anchor unavailable")
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return "", nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var row struct {
		Cursor string `json:"__CURSOR"`
	}
	if decoder.Decode(&row) != nil {
		return "", errors.New("journal anchor unavailable")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF || len(row.Cursor) == 0 || len(row.Cursor) > 8192 || strings.IndexFunc(row.Cursor, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
		return "", errors.New("journal anchor unavailable")
	}
	return row.Cursor, nil
}

// ReadJournalAnchor obtains the newest global cursor before source catchup.
// Empty output is distinct from a read/parse failure and starts follow at the
// retained beginning. Tests inject a fake reader and never run journalctl.
func ReadJournalAnchor(parent context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "journalctl", "--quiet", "--no-pager", "-n", "1", "-o", "json", "--output-fields=__CURSOR")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", errors.New("journal anchor unavailable")
	}
	if err := cmd.Start(); err != nil {
		return "", errors.New("journal anchor unavailable")
	}
	raw, readErr := io.ReadAll(io.LimitReader(pipe, maxJournalAnchorBytes+1))
	if readErr != nil || len(raw) > maxJournalAnchorBytes {
		cancel()
	}
	waitErr := cmd.Wait()
	if readErr != nil || waitErr != nil || ctx.Err() != nil || len(raw) > maxJournalAnchorBytes {
		return "", errors.New("journal anchor unavailable")
	}
	return parseJournalAnchor(raw)
}

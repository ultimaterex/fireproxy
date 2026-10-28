package svclogs

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"fireproxy/pkg/agentws"
)

// ACLFileReader reads notable ACL lines via byte offset (like ACLTracker).
type ACLFileReader struct {
	Path          string
	Offset        int64
	SavedIdentity string // identity associated with the acknowledged offset
	ReadIdentity  string // identity observed during the latest read, pending ACK
	ReadMore      bool   // complete progress was made while bytes remain
}

// ReadNotable returns new notable lines and the offset after a successful read.
// Caller should persist newOffset only after server ack.
func (r *ACLFileReader) ReadNotable(max int) (lines []agentws.LogLine, newOffset int64, err error) {
	if r == nil || r.Path == "" {
		return nil, 0, nil
	}
	f, err := os.Open(r.Path)
	if err != nil {
		return nil, r.Offset, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, r.Offset, err
	}
	identity := aclFileIdentity(f, fi)
	r.ReadIdentity = identity
	r.ReadMore = false
	size := fi.Size()
	off := r.Offset
	if size < off || r.SavedIdentity != "" && identity != "" && r.SavedIdentity != identity {
		off = 0
	}
	if _, err := f.Seek(off, 0); err != nil {
		return nil, off, err
	}
	consumed := off
	// Bound each invocation even when a file contains no notable rows. A partial
	// line at this boundary is left for the next read, just as at file EOF.
	sc := bufio.NewScanner(io.LimitReader(f, maxACLReadBytes))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	// Scanner reads ahead. Track split advances, including CRLF, rather than the
	// file descriptor position or stat size, so a capped batch leaves unread rows.
	sc.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		// A writer may append a newline or continuation later. Do not emit or
		// commit an unterminated tail as a complete event.
		if atEOF && bytes.IndexByte(data, '\n') < 0 {
			return 0, nil, nil
		}
		advance, token, err := bufio.ScanLines(data, atEOF)
		consumed += int64(advance)
		return advance, token, err
	})
	now := time.Now().Unix()
	for sc.Scan() {
		text := sc.Text()
		if !notableACL(text) || !QuietKeep("info", text) {
			continue
		}
		eventID := ""
		if identity != "" {
			eventID = fmt.Sprintf("acl:%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%s", identity, consumed, text))))
		}
		lines = append(lines, agentws.LogLine{EventID: eventID, TS: now, Source: "dnsmasq", Severity: "warn", Line: text})
		if max > 0 && len(lines) >= max {
			break
		}
	}
	if err := sc.Err(); err != nil {
		return lines, off, err
	}
	// Include growth during the read in the bounded catchup decision.
	if latest, err := f.Stat(); err == nil {
		size = latest.Size()
	} else {
		return lines, off, err
	}
	r.ReadMore = consumed > off && consumed < size
	return lines, consumed, nil
}

func notableACL(line string) bool { return strings.Contains(line, "[ACL][Blocked]") }

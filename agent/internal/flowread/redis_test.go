package flowread

import (
	"bufio"
	"context"
	model "fireproxy/pkg/flowread"
	"fmt"
	"github.com/redis/go-redis/v9"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// This RESP fixture checks the actual go-redis transaction command stream. It
// freezes one dataset for EXEC, rather than emulating live offset continuation.
func TestRedisAtomicTransactionIncludesAllTimestampTies(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	commands := make(chan [][]string, 1)
	done := make(chan error, 1)
	rows := make([]model.Member, 6001)
	for i := range rows {
		rows[i] = model.Member{Score: 1500, Value: fmt.Sprintf(`{"mac":"02:00:00:00:00:01","sh":"192.0.2.1","dh":"203.0.113.1","lh":"192.0.2.1","ob":1,"rb":2,"private":"SECRET-%d"}`, i)}
	}
	go func() {
		conn, e := listener.Accept()
		if e != nil {
			done <- e
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		var pending [][]string
		for {
			command, e := readRESPCommand(reader)
			if e != nil {
				if e != io.EOF {
					done <- e
				} else {
					done <- nil
				}
				return
			}
			name := strings.ToLower(command[0])
			switch name {
			case "hello":
				fmt.Fprint(writer, "-ERR unknown command 'hello'\r\n")
			case "client":
				fmt.Fprint(writer, "+OK\r\n")
			case "multi":
				pending = [][]string{}
				fmt.Fprint(writer, "+OK\r\n")
			case "exec":
				var values []any
				for _, queued := range pending {
					values = append(values, flowCommandResult(queued, rows))
				}
				writeRESP(writer, values)
				commands <- pending
				pending = nil
			default:
				if pending == nil {
					fmt.Fprint(writer, "-ERR unexpected nontransactional command\r\n")
				} else {
					pending = append(pending, command)
					fmt.Fprint(writer, "+QUEUED\r\n")
				}
			}
			if e = writer.Flush(); e != nil {
				done <- e
				return
			}
		}
	}()
	client := redis.NewClient(&redis.Options{Addr: listener.Addr().String(), Protocol: 2, DisableIdentity: true, MaxRetries: -1, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second})
	defer client.Close()
	q := model.Query{Scope: "network", Outcome: "observed", Begin: 1000000, End: 2000000}
	snapshot, err := model.Capture(context.Background(), &Redis{Client: client}, q, time.Unix(2001, 0))
	if err != nil || len(snapshot.Records) != 6001 {
		t.Fatalf("transaction snapshot %d %v", len(snapshot.Records), err)
	}
	select {
	case calls := <-commands:
		if len(calls) != 5 {
			t.Fatalf("commands %+v", calls)
		}
		wanted := []string{"exists", "zcard", "zcount", "zrange", "zrevrangebyscore"}
		for i, call := range calls {
			if strings.ToLower(call[0]) != wanted[i] || call[1] != "flow:conn:system" {
				t.Fatalf("unexpected source command %+v", call)
			}
		}
		last := strings.ToLower(strings.Join(calls[4], " "))
		if !strings.Contains(last, "2000.000 1000.000 withscores limit 0 10001") {
			t.Fatalf("inclusive bounded full read: %s", last)
		}
	case <-time.After(time.Second):
		t.Fatal("no EXEC transcript")
	}
	_ = client.Close()
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("fixture did not close")
	}
}
func readRESPCommand(reader *bufio.Reader) ([]string, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(line, "*") {
		return nil, fmt.Errorf("array required")
	}
	n, err := strconv.Atoi(strings.TrimSpace(line[1:]))
	if err != nil {
		return nil, err
	}
	values := make([]string, n)
	for i := range values {
		line, err = reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(line, "$") {
			return nil, fmt.Errorf("bulk required")
		}
		size, e := strconv.Atoi(strings.TrimSpace(line[1:]))
		if e != nil || size < 0 || size > 1024 {
			return nil, fmt.Errorf("command size")
		}
		raw := make([]byte, size+2)
		if _, e = io.ReadFull(reader, raw); e != nil {
			return nil, e
		}
		values[i] = string(raw[:size])
	}
	return values, nil
}
func writeRESP(writer *bufio.Writer, value any) {
	switch v := value.(type) {
	case int64:
		fmt.Fprintf(writer, ":%d\r\n", v)
	case string:
		fmt.Fprintf(writer, "$%d\r\n%s\r\n", len(v), v)
	case []any:
		fmt.Fprintf(writer, "*%d\r\n", len(v))
		for _, entry := range v {
			writeRESP(writer, entry)
		}
	default:
		fmt.Fprint(writer, "$-1\r\n")
	}
}
func flowCommandResult(command []string, all []model.Member) any {
	name := strings.ToLower(command[0])
	rows := append([]model.Member(nil), all...)
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Score != rows[j].Score {
			return rows[i].Score > rows[j].Score
		}
		return rows[i].Value > rows[j].Value
	})
	switch name {
	case "exists":
		return int64(1)
	case "zcard":
		return int64(len(rows))
	case "zcount":
		min, _ := strconv.ParseFloat(command[2], 64)
		max, _ := strconv.ParseFloat(command[3], 64)
		var count int64
		for _, row := range rows {
			if row.Score >= min && row.Score <= max {
				count++
			}
		}
		return count
	case "zrange":
		if len(rows) == 0 {
			return []any{}
		}
		row := rows[len(rows)-1]
		return []any{row.Value, strconv.FormatFloat(row.Score, 'g', -1, 64)}
	case "zrevrangebyscore":
		max, _ := strconv.ParseFloat(command[2], 64)
		min, _ := strconv.ParseFloat(command[3], 64)
		limit, _ := strconv.Atoi(command[len(command)-1])
		out := []any{}
		for _, row := range rows {
			if row.Score >= min && row.Score <= max && len(out)/2 < limit {
				out = append(out, row.Value, strconv.FormatFloat(row.Score, 'g', -1, 64))
			}
		}
		return out
	}
	return nil
}

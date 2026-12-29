package alarmarchive

import (
	"bufio"
	"context"
	"errors"
	model "fireproxy/pkg/alarmarchive"
	"fmt"
	"github.com/redis/go-redis/v9"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestFixedBoundedReadOnlyArchiveCapture(t *testing.T) {
	reply := []any{int64(1), int64(2), int64(0), []any{"42", "1700000200.25", "43", "1700000200.25"}, []any{int64(1), int64(3), "gid"}}
	client, commands := redisFixture(t, reply, "")
	snapshot, err := model.Capture(context.Background(), &Redis{Client: client}, time.Unix(1700000000, 0))
	if err != nil || len(snapshot.Records) != 2 || snapshot.Records[0].Score != 1700000200.25 || snapshot.SourceIdentity.State != "reported" {
		t.Fatalf("capture: %+v, %v", snapshot, err)
	}
	command := <-commands
	if len(command) != 6 || strings.ToLower(command[0]) != "eval" || command[1] != readScript || command[2] != "2" || command[3] != ArchiveKey || command[4] != "sys:ept" || command[5] != strconv.Itoa(model.MaxRecords) {
		t.Fatal("unexpected keys or bound")
	}
	allowed := map[string]bool{"TYPE": true, "HEXISTS": true, "HSTRLEN": true, "HGET": true, "EXISTS": true, "ZCARD": true, "ZRANGE": true}
	matches := regexp.MustCompile(`redis.call\('([^']+)'`).FindAllStringSubmatch(readScript, -1)
	if len(matches) == 0 {
		t.Fatal("no script commands inspected")
	}
	for _, match := range matches {
		if !allowed[match[1]] {
			t.Fatalf("unexpected Redis command %s", match[1])
		}
	}
	if strings.Index(readScript, "if count > tonumber(ARGV[1])") > strings.Index(readScript, "local rows = redis.call('ZRANGE'") {
		t.Fatal("member read before limit check")
	}
}
func TestMalformedAndOverflowReplies(t *testing.T) {
	for _, tc := range []struct {
		name      string
		reply     any
		sourceErr string
		wantError bool
		overflow  bool
	}{
		{"overflow", []any{int64(1), int64(model.MaxRecords + 1), int64(1), []any{}, []any{int64(0), int64(0), ""}}, "", false, true},
		{"bad-shape", []any{int64(1)}, "", true, false},
		{"bad-score", []any{int64(1), int64(1), int64(0), []any{"1", "bad"}, []any{int64(0), int64(0), ""}}, "", true, false},
		{"source-error", nil, "ERR PRIVATE SOURCE", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, _ := redisFixture(t, tc.reply, tc.sourceErr)
			snap, err := model.Capture(context.Background(), &Redis{Client: client}, time.Unix(1700000000, 0))
			if tc.wantError {
				if err == nil || !errors.Is(err, model.ErrMalformed) && !errors.Is(err, model.ErrUnavailable) || strings.Contains(err.Error(), "PRIVATE") {
					t.Fatalf("error %v", err)
				}
				return
			}
			if err != nil || snap.Overflow != tc.overflow {
				t.Fatalf("snapshot %+v %v", snap, err)
			}
		})
	}
}

func redisFixture(t *testing.T, reply any, sourceErr string) (*redis.Client, <-chan []string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	commands := make(chan []string, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		reader := bufio.NewReader(conn)
		writer := bufio.NewWriter(conn)
		for {
			command, err := readCommand(reader)
			if err != nil {
				return
			}
			switch strings.ToLower(command[0]) {
			case "hello":
				fmt.Fprint(writer, "-ERR unknown command 'hello'\r\n")
			case "client":
				fmt.Fprint(writer, "+OK\r\n")
			case "eval":
				commands <- command
				if sourceErr != "" {
					fmt.Fprintf(writer, "-%s\r\n", sourceErr)
				} else {

					writeValue(writer, reply)
				}
			default:
				fmt.Fprint(writer, "-ERR unexpected command\r\n")
			}
			if writer.Flush() != nil {
				return
			}
		}
	}()
	client := redis.NewClient(&redis.Options{Addr: listener.Addr().String(), Protocol: 2, DisableIdentity: true, MaxRetries: -1, ReadTimeout: time.Second, WriteTimeout: time.Second})
	t.Cleanup(func() {
		_ = client.Close()
		_ = listener.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Error("fixture leaked")
		}
	})
	return client, commands
}
func readCommand(reader *bufio.Reader) ([]string, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(line, "*") {
		return nil, fmt.Errorf("array required")
	}
	n, err := strconv.Atoi(strings.TrimSpace(line[1:]))
	if err != nil || n < 1 || n > 16 {
		return nil, fmt.Errorf("command count")
	}
	out := make([]string, n)
	for i := range out {
		line, err = reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(line, "$") {
			return nil, fmt.Errorf("bulk required")
		}
		size, err := strconv.Atoi(strings.TrimSpace(line[1:]))
		if err != nil || size < 0 || size > 65536 {
			return nil, fmt.Errorf("bulk size")
		}
		value := make([]byte, size+2)
		if _, err = io.ReadFull(reader, value); err != nil {
			return nil, err
		}
		out[i] = string(value[:size])
	}
	return out, nil
}
func writeValue(writer *bufio.Writer, value any) {
	switch v := value.(type) {
	case int64:
		fmt.Fprintf(writer, ":%d\r\n", v)
	case string:
		fmt.Fprintf(writer, "$%d\r\n%s\r\n", len(v), v)
	case []any:
		fmt.Fprintf(writer, "*%d\r\n", len(v))
		for _, row := range v {
			writeValue(writer, row)
		}
	default:
		fmt.Fprint(writer, "$-1\r\n")
	}
}

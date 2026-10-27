package scantasks

import (
	"bufio"
	"context"
	"errors"
	model "fireproxy/pkg/scantasks"
	"fireproxy/pkg/sourceidentity"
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

func TestRedisUsesOneFixedAtomicReadOnlyBoundedScript(t *testing.T) {
	payload := `{"02:00:00:00:00:01":{"state":"queued","ts":1700000000,"results":[{"password":"SECRET"}]}}`
	result := []any{int64(1), int64(1), int64(len(payload)), payload, int64(0), int64(1), "scanning", int64(8), int64(1), "1700000001", int64(10)}
	client, commands := redisFixture(t, result, "")
	snapshot, err := model.Capture(context.Background(), &Redis{Client: client}, time.Now())
	if err != nil || !snapshot.TasksComplete || len(snapshot.Tasks) != 1 || snapshot.Status != "scanning" {
		t.Fatalf("read %v %+v", err, snapshot)
	}
	command := <-commands
	if len(command) != 7 || strings.ToLower(command[0]) != "eval" || command[1] != readScript || command[2] != "3" || command[3] != TasksKey || command[4] != StatusKey || command[5] != "sys:ept" || command[6] != strconv.Itoa(model.MaxSourceBytes) {
		t.Fatal("read accepted arbitrary keys or unbounded commands")
	}
	allowed := map[string]bool{"TYPE": true, "EXISTS": true, "HEXISTS": true, "HSTRLEN": true, "HGET": true, "STRLEN": true, "GET": true}
	for _, match := range regexp.MustCompile(`redis.call\('([^']+)'`).FindAllStringSubmatch(readScript, -1) {
		if !allowed[match[1]] {
			t.Fatal("mutating Redis command in read script")
		}
	}
	if strings.Index(readScript, "if size > tonumber(ARGV[1])") > strings.Index(readScript, "tasks = redis.call('HGET'") {
		t.Fatal("task value fetched before size guard")
	}
}
func TestRedisAbsenceOverflowAndMalformedReplies(t *testing.T) {
	for _, tc := range []struct {
		name      string
		reply     any
		sourceErr string
		malformed bool
		overflow  bool
		missing   bool
	}{
		{name: "missing", reply: []any{int64(0), int64(0), int64(0), "", int64(0), int64(0), "", int64(0), int64(0), "", int64(0)}, missing: true},
		{name: "overflow", reply: []any{int64(1), int64(1), int64(model.MaxSourceBytes + 1), "", int64(1), int64(0), "", int64(0), int64(0), "", int64(0)}, overflow: true},
		{name: "bad-shape", reply: []any{int64(1)}, malformed: true},
		{name: "bad-flag", reply: []any{int64(2), int64(0), int64(0), "", int64(0), int64(0), "", int64(0), int64(0), "", int64(0)}, malformed: true},
		{name: "bad-type", reply: []any{int64(1), int64(0), "0", "", int64(0), int64(0), "", int64(0), int64(0), "", int64(0)}, malformed: true},
		{name: "wrong-type-redis-key", sourceErr: "WRONGTYPE SECRET source internals"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, _ := redisFixture(t, tc.reply, tc.sourceErr)
			raw, err := (&Redis{Client: client}).Read(context.Background())
			if tc.malformed {
				if !errors.Is(err, model.ErrMalformed) {
					t.Fatal("malformed shape accepted")
				}
				return
			}
			if tc.sourceErr != "" {
				if err != model.ErrUnavailable {
					t.Fatal("raw source error leaked")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			snapshot, err := model.Normalize(raw, time.Now())
			if err != nil || snapshot.Overflow != tc.overflow || snapshot.TasksPresent == tc.missing || snapshot.TasksComplete {
				t.Fatalf("unknown/overflow claimed complete %v %+v", err, snapshot)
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
					if fields, ok := reply.([]any); ok && len(fields) == 11 {
						reply = append(fields, []any{int64(0), int64(0), ""})
					}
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

func TestAtomicIdentityMetadataValidation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
		state string
		bad   bool
	}{
		{"reported", []any{int64(1), int64(4), " Gid"}, "reported", false},
		{"missing", []any{int64(0), int64(0), ""}, "missing", false},
		{"wrongtype-or-empty", []any{int64(1), int64(0), ""}, "invalid", false},
		{"overflow", []any{int64(1), int64(257), ""}, "overflow", false},
		{"missing-size", []any{int64(0), int64(4), " Gid"}, "", true},
		{"bad-shape", []any{int64(0)}, "", true},
		{"bad-flag", []any{int64(2), int64(0), ""}, "", true},
		{"bad-length", []any{int64(1), int64(5), " Gid"}, "", true},
		{"overflow-value", []any{int64(1), int64(257), "secret"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := parseIdentity(tc.value)
			if tc.bad {
				if err != model.ErrMalformed {
					t.Fatal("malformed identity accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			s, err := sourceidentity.Normalize(*raw, time.Now())
			if err != nil || s.State != tc.state {
				t.Fatalf("identity %v %+v", err, s)
			}
			if tc.state != "reported" && s.Digest != "" {
				t.Fatal("unknown identity got digest")
			}
		})
	}
}

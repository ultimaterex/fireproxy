package sourceidentity

import (
	"bufio"
	"context"
	"errors"
	model "fireproxy/pkg/sourceidentity"
	"fmt"
	"github.com/redis/go-redis/v9"
	"io"
	"net"

	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRedisFixedIdentityFieldAndBounds(t *testing.T) {
	for _, tc := range []struct {
		name      string
		reply     any
		sourceErr string
		want      string
	}{
		{"reported", []any{int64(1), int64(4), " Gid"}, "", "reported"},
		{"missing", []any{int64(0), int64(0), ""}, "", "missing"},
		{"empty", []any{int64(1), int64(0), ""}, "", "invalid"},
		{"overflow", []any{int64(1), int64(257), ""}, "", "overflow"},
		{"badshape", []any{int64(1)}, "", "malformed"},
		{"badflag", []any{int64(2), int64(0), ""}, "", "malformed"},
		{"badtype", []any{int64(1), "4", " Gid"}, "", "malformed"},
		{"badlength", []any{int64(1), int64(5), " Gid"}, "", "malformed"},
		{"overflowpayload", []any{int64(1), int64(257), "secret"}, "", "malformed"},
		{"sourceerror", nil, "WRONGTYPE SECRET", "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, commands := redisFixture(t, tc.reply, tc.sourceErr)
			snapshot, err := model.Capture(context.Background(), &Redis{Client: client}, time.Now())
			command := <-commands
			if len(command) != 5 || strings.ToLower(command[0]) != "eval" || command[1] != readScript || command[2] != "1" || command[3] != "sys:ept" || command[4] != "256" {
				t.Fatal("unbounded or nonfixed identity read")
			}
			if tc.want == "malformed" {
				if !errors.Is(err, model.ErrMalformed) {
					t.Fatalf("malformed accepted: %v", err)
				}
				return
			}
			if tc.want == "unavailable" {
				if err != model.ErrUnavailable {
					t.Fatalf("source error leaked: %v", err)
				}
				return
			}
			if err != nil || snapshot.State != tc.want {
				t.Fatalf("capture %v %+v", err, snapshot)
			}
			if snapshot.State == "reported" {
				want, _ := model.Digest(" Gid")
				if snapshot.Digest != want {
					t.Fatal("opaque identifier canonicalized")
				}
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

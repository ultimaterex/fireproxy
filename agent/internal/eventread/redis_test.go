package eventread

import (
	"bufio"
	"context"
	"errors"
	model "fireproxy/pkg/eventread"
	"fireproxy/pkg/sourceidentity"
	"fmt"
	"io"
	"net"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Synthetic loopback RESP peer. No actual Redis service or Lua is executed.
// It verifies the fixed script/arguments and enforces that script's return budget.
func redisFixture(t *testing.T, source string, rows []model.Member, mode string) (*redis.Client, <-chan []string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	commands := make(chan []string, 1)
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		reader, writer := bufio.NewReader(conn), bufio.NewWriter(conn)
		for {
			command, err := readRESPCommand(reader)
			if err != nil {
				if err == io.EOF {
					done <- nil
				} else {
					done <- err
				}
				return
			}
			switch strings.ToLower(command[0]) {
			case "hello":
				fmt.Fprint(writer, "-ERR unknown command 'hello'\r\n")
			case "client":
				fmt.Fprint(writer, "+OK\r\n")
			case "eval":
				commands <- command
				writeRESP(writer, eventScriptResult(command, (model.Query{Source: source}).Key(), rows, mode))
			default:
				fmt.Fprint(writer, "-ERR unexpected source command\r\n")
			}
			if err := writer.Flush(); err != nil {
				done <- err
				return
			}
		}
	}()
	client := redis.NewClient(&redis.Options{Addr: listener.Addr().String(), Protocol: 2, DisableIdentity: true, MaxRetries: -1, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second})
	t.Cleanup(func() {
		_ = client.Close()
		_ = listener.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(time.Second):
			t.Error("RESP fixture did not stop")
		}
	})
	return client, commands
}
func TestRedisAtomicFrozenReadIncludesEveryEqualTimeMember(t *testing.T) {
	for _, source := range []string{"system", "activity"} {
		t.Run(source, func(t *testing.T) {
			score := 1500.0
			if source == "system" {
				score *= 1000
			}
			rows := []model.Member{}
			for i := 0; i < 6001; i++ {
				value := fmt.Sprintf(`{"ts":%g,"event_type":"state","state_type":"wan_conn","private":"SECRET-%d"}`, score, i)
				if source == "activity" {
					value = fmt.Sprintf(`{"ts":1500,"mtype":"cmd","action":{"item":"policy","value":{"credential":"SECRET-%d"}}}`, i)
				}
				rows = append(rows, model.Member{Value: value, Score: score})
			}
			client, transcript := redisFixture(t, source, rows, "")
			query := model.Query{Source: source, Scope: "retained"}
			snapshot, err := model.Capture(context.Background(), &Redis{Client: client}, query, time.Unix(2001, 0))
			if err != nil || len(snapshot.Records) != 6001 || snapshot.RawCount != 6001 {
				t.Fatalf("lost timestamp ties: records%d %v", len(snapshot.Records), err)
			}
			call := <-transcript
			if len(call) != 10 || call[1] != readScript || call[2] != "2" || call[3] != query.Key() || call[4] != "sys:ept" || call[5] != "-inf" || call[6] != "+inf" || call[7] != "10000" || call[8] != "65536" || call[9] != "8388608" {
				t.Fatalf("unverified script/keys/limits %+v", call)
			}
		})
	}
}
func TestRedisGuardsSourceBytesBeforeReturningMemberPayloads(t *testing.T) {
	if !strings.Contains(readScript, "math.min(128, count - offset)") || strings.Index(readScript, "count > maxRows") > strings.Index(readScript, "ZREVRANGEBYSCORE") || strings.Index(readScript, "size > maxMember") > strings.Index(readScript, "rows[#rows + 1]") || strings.Index(readScript, "bytes > maxBytes") > strings.Index(readScript, "rows[#rows + 1]") {
		t.Fatal("script must guard rows/bytes before returning bounded chunks")
	}
	for _, test := range []struct {
		name string
		rows []model.Member
	}{{"member", []model.Member{{Value: strings.Repeat("x", model.MaxMemberBytes+1), Score: 1500000}}}, {"aggregate", func() []model.Member {
		rows := []model.Member{}
		for i := 0; i < 129; i++ {
			rows = append(rows, model.Member{Value: strings.Repeat("x", model.MaxMemberBytes), Score: 1500000})
		}
		return rows
	}()}, {"count", make([]model.Member, model.MaxRecords+1)}} {
		t.Run(test.name, func(t *testing.T) {
			client, _ := redisFixture(t, "system", test.rows, "")
			raw, err := (&Redis{Client: client}).Read(context.Background(), model.Query{Source: "system", Scope: "retained"})
			if !errors.Is(err, model.ErrLimit) || raw.Rows != nil {
				t.Fatalf("oversized source payload became partial success %+v %v", raw, err)
			}
		})
	}
	// Script has no source mutations, key scans, or arbitrary caller command hooks.
	for _, mutation := range []string{"'SET'", "'HSET'", "'ZADD'", "'DEL'", "'SCAN'", "'KEYS'"} {
		if strings.Contains(strings.ToUpper(readScript), mutation) {
			t.Fatalf("unexpected operation %s", mutation)
		}
	}
}
func TestRedisWindowUnitsAndSourceErrors(t *testing.T) {
	for _, source := range []string{"system", "activity"} {
		t.Run(source, func(t *testing.T) {
			client, transcript := redisFixture(t, source, []model.Member{{Value: `{"ts":1500}`, Score: 1500}}, "")
			q := model.Query{Source: source, Scope: "window", Begin: 1000123, End: 2000456}
			_, err := (&Redis{Client: client}).Read(context.Background(), q)
			if err != nil {
				t.Fatal(err)
			}
			call := <-transcript
			min, max := "1000.123", "2000.456"
			if source == "system" {
				min, max = "1000123", "2000456"
			}
			if call[5] != min || call[6] != max {
				t.Fatalf("wrong source units %+v", call)
			}
		})
	}
	for _, mode := range []string{"missing", "error"} {
		t.Run(mode, func(t *testing.T) {
			client, _ := redisFixture(t, "system", []model.Member{}, mode)
			snapshot, err := model.Capture(context.Background(), &Redis{Client: client}, model.Query{Source: "system", Scope: "retained"}, time.Unix(2001, 0))
			if !errors.Is(err, model.ErrUnavailable) || snapshot.Records != nil {
				t.Fatalf("source failure became complete empty history %+v %v", snapshot, err)
			}
		})
	}
}
func TestRedisRejectsUnallowlistedOrInvalidQueriesWithoutConnection(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "synthetic.invalid:1", Dialer: func(context.Context, string, string) (net.Conn, error) {
		t.Error("invalid query attempted a source connection")
		return nil, errors.New("test forbids connections")
	}})
	defer client.Close()
	for _, q := range []model.Query{{Source: "arbitrary:key", Scope: "retained"}, {Source: "system", Scope: "retained", Begin: 1}, {Source: "system", Scope: "window", Begin: 0, End: 1}} {
		if _, err := (&Redis{Client: client}).Read(context.Background(), q); !errors.Is(err, model.ErrInvalid) {
			t.Fatalf("invalid query reached network %+v %v", q, err)
		}
	}
}
func eventScriptResult(command []string, key string, all []model.Member, mode string) any {
	if len(command) != 10 || command[1] != readScript || command[2] != "2" || command[3] != key || command[4] != "sys:ept" {
		return errors.New("unallowlisted script/key")
	}
	if mode == "error" {
		return errors.New("synthetic source failure")
	}
	if mode == "missing" || len(all) == 0 {
		return []any{"unavailable"}
	}
	rows := append([]model.Member(nil), all...)
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Score == rows[j].Score {
			return rows[i].Value > rows[j].Value
		}
		return rows[i].Score > rows[j].Score
	})
	min, max := command[5], command[6]
	matched := []model.Member{}
	for _, row := range rows {
		low, high := true, true
		if min != "-inf" {
			value, _ := strconv.ParseFloat(min, 64)
			low = row.Score >= value
		}
		if max != "+inf" {
			value, _ := strconv.ParseFloat(max, 64)
			high = row.Score <= value
		}
		if low && high {
			matched = append(matched, row)
		}
	}
	if len(matched) > model.MaxRecords {
		return []any{"limit"}
	}
	bytes := 0
	values := []any{}
	for _, row := range matched {
		bytes += len(row.Value)
		if len(row.Value) > model.MaxMemberBytes || bytes > model.MaxBytes {
			return []any{"limit"}
		}
		values = append(values, row.Value, strconv.FormatFloat(row.Score, 'f', -1, 64))
	}
	return []any{"ok", int64(len(rows)), int64(len(matched)), strconv.FormatFloat(rows[len(rows)-1].Score, 'f', -1, 64), strconv.FormatFloat(rows[0].Score, 'f', -1, 64), values, []any{int64(0), int64(0), ""}}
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
	if err != nil || n < 1 || n > 20 {
		return nil, fmt.Errorf("command length")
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
		if err != nil || size < 0 || size > 16384 {
			return nil, fmt.Errorf("command argument length")
		}
		value := make([]byte, size+2)
		if _, err = io.ReadFull(reader, value); err != nil {
			return nil, err
		}
		out[i] = string(value[:size])
	}
	return out, nil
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
	case error:
		fmt.Fprintf(writer, "-ERR %s\r\n", v.Error())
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

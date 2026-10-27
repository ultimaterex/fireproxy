// Package scantasks reads fixed persisted task metadata without invoking router
// APIs, scan commands, cleanup or the status-mutating weakPasswordScanTasks getter.
package scantasks

import (
	"context"
	model "fireproxy/pkg/scantasks"
	"fireproxy/pkg/sourceidentity"
	"github.com/redis/go-redis/v9"
	"time"
)

const TasksKey = "sys:scan:weak_password"
const StatusKey = "weak_password_scan:status"

// The fixed read-only script keeps the byte bound and all metadata in one atomic
// observation. It cannot accept caller-selected keys or arbitrary Redis commands.
const readScript = `
local identity = {0, 0, ''}
local identity_type = redis.call('TYPE', KEYS[3]).ok
if identity_type == 'hash' then
 local identity_present = redis.call('HEXISTS', KEYS[3], 'gid')
 local identity_size = redis.call('HSTRLEN', KEYS[3], 'gid')
 local identity_value = ''
 if identity_present == 1 and identity_size <= 256 then identity_value = redis.call('HGET', KEYS[3], 'gid') end
 identity = {identity_present, identity_size, identity_value}
elseif identity_type ~= 'none' then identity = {1, 0, ''} end
local exists = redis.call('EXISTS', KEYS[1])
local present = redis.call('HEXISTS', KEYS[1], 'tasks')
local size = redis.call('HSTRLEN', KEYS[1], 'tasks')
local tasks = ''
local overflow = 0
if size > tonumber(ARGV[1]) then overflow = 1
elseif present == 1 then tasks = redis.call('HGET', KEYS[1], 'tasks') end
local status_present = redis.call('EXISTS', KEYS[2])
local status_size = redis.call('STRLEN', KEYS[2])
local status = ''
if status_present == 1 and status_size <= 64 then status = redis.call('GET', KEYS[2]) end
local completed_present = redis.call('HEXISTS', KEYS[1], 'lastCompletedScanTs')
local completed_size = redis.call('HSTRLEN', KEYS[1], 'lastCompletedScanTs')
local completed = ''
if completed_present == 1 and completed_size <= 64 then completed = redis.call('HGET', KEYS[1], 'lastCompletedScanTs') end
return {exists, present, size, tasks, overflow, status_present, status, status_size, completed_present, completed, completed_size, identity}
`

type Redis struct{ Client *redis.Client }

func (r *Redis) Read(ctx context.Context) (model.Raw, error) {
	if r == nil || r.Client == nil {
		return model.Raw{}, model.ErrUnavailable
	}
	result, err := r.Client.Eval(ctx, readScript, []string{TasksKey, StatusKey, "sys:ept"}, model.MaxSourceBytes).Slice()
	if err != nil {
		return model.Raw{}, model.ErrUnavailable
	}
	if len(result) != 12 {
		return model.Raw{}, model.ErrMalformed
	}
	identity, err := parseIdentity(result[11])
	if err != nil {
		return model.Raw{}, err
	}
	numbers := map[int]int64{}
	for _, index := range []int{0, 1, 2, 4, 5, 7, 8, 10} {
		n, ok := result[index].(int64)
		if !ok || n < 0 {
			return model.Raw{}, model.ErrMalformed
		}
		numbers[index] = n
	}
	for _, index := range []int{0, 1, 4, 5, 8} {
		if numbers[index] > 1 {
			return model.Raw{}, model.ErrMalformed
		}
	}
	texts := map[int]string{}
	for _, index := range []int{3, 6, 9} {
		text, ok := result[index].(string)
		if !ok {
			return model.Raw{}, model.ErrMalformed
		}
		texts[index] = text
	}
	if len(texts[6]) > 64 || len(texts[9]) > 64 || numbers[7] <= 64 && int64(len(texts[6])) != numbers[7] || numbers[10] <= 64 && int64(len(texts[9])) != numbers[10] {
		return model.Raw{}, model.ErrMalformed
	}
	return model.Raw{SourceIdentity: identity, Exists: numbers[0] == 1, TasksPresent: numbers[1] == 1, SourceBytes: numbers[2], TasksJSON: texts[3], Overflow: numbers[4] == 1, StatusPresent: numbers[5] == 1, Status: texts[6], StatusOmitted: numbers[7] > 64, LastCompletedPresent: numbers[8] == 1, LastCompletedText: texts[9], LastCompletedOmitted: numbers[10] > 64}, nil
}

func parseIdentity(value any) (*sourceidentity.Raw, error) {
	fields, ok := value.([]interface{})
	if !ok || len(fields) != 3 {
		return nil, model.ErrMalformed
	}
	present, p := fields[0].(int64)
	size, z := fields[1].(int64)
	text, t := fields[2].(string)
	if !p || !z || !t || (present != 0 && present != 1) {
		return nil, model.ErrMalformed
	}
	raw := sourceidentity.Raw{Present: present == 1, Size: size, Value: text}
	if _, err := sourceidentity.Normalize(raw, time.Now()); err != nil {
		return nil, model.ErrMalformed
	}
	return &raw, nil
}

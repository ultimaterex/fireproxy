// Package alarmarchive performs one fixed-key, read-only archive observation.
package alarmarchive

import (
	"context"
	model "fireproxy/pkg/alarmarchive"
	"fireproxy/pkg/sourceidentity"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const ArchiveKey = "alarm_archive"

// Count is checked before reading members. Source identity is observed in the
// same transaction; neither a caller-selected key nor a mutation is accepted.
const readScript = `
local identity = {0, 0, ''}
local identity_type = redis.call('TYPE', KEYS[2]).ok
if identity_type == 'hash' then
 local present = redis.call('HEXISTS', KEYS[2], 'gid')
 local size = redis.call('HSTRLEN', KEYS[2], 'gid')
 local value = ''
 if present == 1 and size <= 256 then value = redis.call('HGET', KEYS[2], 'gid') end
 identity = {present, size, value}
elseif identity_type ~= 'none' then identity = {1, 0, ''} end
local kind = redis.call('TYPE', KEYS[1]).ok
if kind ~= 'zset' and kind ~= 'none' then return redis.error_reply('invalid archive type') end
local exists = redis.call('EXISTS', KEYS[1])
local count = redis.call('ZCARD', KEYS[1])
if count > tonumber(ARGV[1]) then return {exists, count, 1, {}, identity} end
local rows = redis.call('ZRANGE', KEYS[1], 0, -1, 'WITHSCORES')
for i = 1, #rows, 2 do
 if string.len(rows[i]) > 16 or string.len(rows[i + 1]) > 64 then return redis.error_reply('invalid archive member') end
end
return {exists, count, 0, rows, identity}
`

type Redis struct{ Client *redis.Client }

func (r *Redis) Read(ctx context.Context) (model.Raw, error) {
	if r == nil || r.Client == nil {
		return model.Raw{}, model.ErrUnavailable
	}
	result, err := r.Client.Eval(ctx, readScript, []string{ArchiveKey, "sys:ept"}, model.MaxRecords).Slice()
	if err != nil {
		return model.Raw{}, model.ErrUnavailable
	}
	if len(result) != 5 {
		return model.Raw{}, model.ErrMalformed
	}
	exists, ok1 := result[0].(int64)
	count, ok2 := result[1].(int64)
	overflow, ok3 := result[2].(int64)
	values, ok4 := result[3].([]interface{})
	identityValues, ok5 := result[4].([]interface{})
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || exists < 0 || exists > 1 || count < 0 || overflow < 0 || overflow > 1 || len(values)%2 != 0 || len(values) > 2*model.MaxRecords || len(identityValues) != 3 {
		return model.Raw{}, model.ErrMalformed
	}
	present, p := identityValues[0].(int64)
	size, z := identityValues[1].(int64)
	value, v := identityValues[2].(string)
	if !p || !z || !v || present < 0 || present > 1 {
		return model.Raw{}, model.ErrMalformed
	}
	identity := sourceidentity.Raw{Present: present == 1, Size: size, Value: value}
	if _, err := sourceidentity.Normalize(identity, time.Now()); err != nil {
		return model.Raw{}, model.ErrMalformed
	}
	out := model.Raw{SourceIdentity: &identity, Exists: exists == 1, Count: count, Overflow: overflow == 1}
	for i := 0; i < len(values); i += 2 {
		id, idOK := values[i].(string)
		score, scoreOK := values[i+1].(string)
		if !idOK || !scoreOK || len(id) > 16 || len(score) > 64 {
			return model.Raw{}, model.ErrMalformed
		}
		n, err := strconv.ParseFloat(score, 64)
		if err != nil {
			return model.Raw{}, model.ErrMalformed
		}
		out.Records = append(out.Records, model.RawRecord{ID: id, Score: n})
	}
	return out, nil
}

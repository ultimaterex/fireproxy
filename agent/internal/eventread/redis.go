package eventread

import (
	"context"
	model "fireproxy/pkg/eventread"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// This fixed script uses read commands only. Count and chunk offsets are frozen
// inside one atomic invocation; no cursor continues against live data. Source
// bytes are checked in Redis before any member payload crosses the connection.
const readScript = `
local key = KEYS[1]
local min = ARGV[1]
local max = ARGV[2]
local maxRows = tonumber(ARGV[3])
local maxMember = tonumber(ARGV[4])
local maxBytes = tonumber(ARGV[5])
if redis.call('EXISTS', key) == 0 then return {'unavailable'} end
local retained = redis.call('ZCARD', key)
local count = redis.call('ZCOUNT', key, min, max)
if count > maxRows then return {'limit'} end
local oldest = redis.call('ZRANGE', key, 0, 0, 'WITHSCORES')
local newest = redis.call('ZREVRANGE', key, 0, 0, 'WITHSCORES')
if retained < 1 or #oldest ~= 2 or #newest ~= 2 then return {'incomplete'} end
local rows = {}
local bytes = 0
local offset = 0
while offset < count do
 local chunk = redis.call('ZREVRANGEBYSCORE', key, max, min, 'WITHSCORES', 'LIMIT', offset, math.min(128, count - offset))
 if #chunk == 0 or #chunk % 2 ~= 0 then return {'incomplete'} end
 for i = 1, #chunk, 2 do
  local size = string.len(chunk[i])
  if size > maxMember then return {'limit'} end
  bytes = bytes + size
  if bytes > maxBytes then return {'limit'} end
  rows[#rows + 1] = chunk[i]
  rows[#rows + 1] = chunk[i + 1]
 end
 offset = offset + #chunk / 2
end
if offset ~= count then return {'incomplete'} end
return {'ok', retained, count, oldest[2], newest[2], rows}
`

type Redis struct{ Client *redis.Client }

func (r *Redis) Read(ctx context.Context, q model.Query) (model.RawFeed, error) {
	if r == nil || r.Client == nil {
		return model.RawFeed{}, model.ErrUnavailable
	}
	if _, err := q.Normalize(time.Now()); err != nil {
		return model.RawFeed{}, model.ErrInvalid
	}
	min, max := q.ScoreBounds()
	value, err := r.Client.Eval(ctx, readScript, []string{q.Key()}, min, max, model.MaxRecords, model.MaxMemberBytes, model.MaxBytes).Result()
	if err != nil {
		return model.RawFeed{}, model.ErrUnavailable
	}
	values, ok := value.([]interface{})
	if !ok || len(values) < 1 {
		return model.RawFeed{}, model.ErrMalformed
	}
	status, ok := values[0].(string)
	if !ok {
		return model.RawFeed{}, model.ErrMalformed
	}
	switch status {
	case "limit":
		return model.RawFeed{}, model.ErrLimit
	case "unavailable":
		return model.RawFeed{}, model.ErrUnavailable
	case "ok":
	default:
		return model.RawFeed{}, model.ErrMalformed
	}
	if len(values) != 6 {
		return model.RawFeed{}, model.ErrMalformed
	}
	retained, ok1 := values[1].(int64)
	count, ok2 := values[2].(int64)
	oldestText, ok3 := values[3].(string)
	newestText, ok4 := values[4].(string)
	rows, ok5 := values[5].([]interface{})
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || count < 0 || count > model.MaxRecords || int64(len(rows)) != count*2 {
		return model.RawFeed{}, model.ErrMalformed
	}
	oldest, e1 := strconv.ParseFloat(oldestText, 64)
	newest, e2 := strconv.ParseFloat(newestText, 64)
	if e1 != nil || e2 != nil {
		return model.RawFeed{}, model.ErrMalformed
	}
	out := model.RawFeed{Key: q.Key(), Exists: true, Retained: retained, WindowCount: count, Oldest: &oldest, Newest: &newest, Rows: []model.Member{}}
	bytes := 0
	for i := 0; i < len(rows); i += 2 {
		member, ok := rows[i].(string)
		scoreText, scoreOK := rows[i+1].(string)
		if !ok || !scoreOK {
			return model.RawFeed{}, model.ErrMalformed
		}
		// Defensive validation also rejects a malformed/misbehaving script reply.
		bytes += len(member)
		if len(member) > model.MaxMemberBytes || bytes > model.MaxBytes {
			return model.RawFeed{}, model.ErrLimit
		}
		score, err := strconv.ParseFloat(scoreText, 64)
		if err != nil {
			return model.RawFeed{}, model.ErrMalformed
		}
		out.Rows = append(out.Rows, model.Member{Value: member, Score: score})
	}
	return out, nil
}

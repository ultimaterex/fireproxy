package sourceidentity

import (
	"context"
	model "fireproxy/pkg/sourceidentity"
	"github.com/redis/go-redis/v9"
)

// Only this one field is read; sys:ept also holds credentials which must never
// be fetched with HGETALL or copied into an observation.
const readScript = `
local present = redis.call('HEXISTS', KEYS[1], 'gid')
local size = redis.call('HSTRLEN', KEYS[1], 'gid')
if present == 0 then return {0, 0, ''} end
if size > tonumber(ARGV[1]) then return {1, size, ''} end
return {1, size, redis.call('HGET', KEYS[1], 'gid')}
`

type Redis struct{ Client *redis.Client }

func (r *Redis) Read(ctx context.Context) (model.Raw, error) {
	if r == nil || r.Client == nil {
		return model.Raw{}, model.ErrUnavailable
	}
	values, err := r.Client.Eval(ctx, readScript, []string{"sys:ept"}, model.MaxSourceBytes).Slice()
	if err != nil {
		return model.Raw{}, model.ErrUnavailable
	}
	if len(values) != 3 {
		return model.Raw{}, model.ErrMalformed
	}
	present, ok1 := values[0].(int64)
	size, ok2 := values[1].(int64)
	value, ok3 := values[2].(string)
	if !ok1 || !ok2 || !ok3 || (present != 0 && present != 1) || size < 0 || len(value) > model.MaxSourceBytes {
		return model.Raw{}, model.ErrMalformed
	}
	if size > model.MaxSourceBytes && value != "" {
		return model.Raw{}, model.ErrMalformed
	}
	if size <= model.MaxSourceBytes && int64(len(value)) != size {
		return model.Raw{}, model.ErrMalformed
	}
	return model.Raw{Present: present == 1, Size: size, Value: value}, nil
}

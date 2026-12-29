package flowread

import (
	"context"
	"fireproxy/pkg/flowread"
	"github.com/redis/go-redis/v9"
	"strconv"
)

// Redis reads only fixed collector feeds. The transaction freezes counts, metadata
// and inclusive range members together; no offset is continued against live sets.
type Redis struct{ Client *redis.Client }

func (r *Redis) Read(ctx context.Context, feeds []flowread.Feed, q flowread.Query) ([]flowread.RawFeed, error) {
	if r == nil || r.Client == nil {
		return nil, flowread.ErrUnavailable
	}
	if len(feeds) < 1 || len(feeds) > 2 {
		return nil, flowread.ErrInvalid
	}
	for _, feed := range feeds {
		if !flowread.AllowedFeed(feed.Key) {
			return nil, flowread.ErrInvalid
		}
	}
	type pending struct {
		exists, retained, count *redis.IntCmd
		oldest, rows            *redis.ZSliceCmd
	}
	commands := make([]pending, len(feeds))
	min, max := strconv.FormatFloat(float64(q.Begin)/1000, 'f', 3, 64), strconv.FormatFloat(float64(q.End)/1000, 'f', 3, 64)
	_, err := r.Client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		for i, feed := range feeds {
			commands[i] = pending{pipe.Exists(ctx, feed.Key), pipe.ZCard(ctx, feed.Key), pipe.ZCount(ctx, feed.Key, min, max), pipe.ZRangeWithScores(ctx, feed.Key, 0, 0), pipe.ZRevRangeByScoreWithScores(ctx, feed.Key, &redis.ZRangeBy{Min: min, Max: max, Offset: 0, Count: flowread.MaxRecords + 1})}
		}
		return nil
	})
	if err != nil {
		return nil, flowread.ErrUnavailable
	}
	out := make([]flowread.RawFeed, len(feeds))
	for i, cmd := range commands {
		entry := flowread.RawFeed{Key: feeds[i].Key, Exists: cmd.exists.Val() == 1, Retained: cmd.retained.Val(), WindowCount: cmd.count.Val(), Rows: []flowread.Member{}}
		if values := cmd.oldest.Val(); len(values) > 0 {
			score := values[0].Score
			entry.Oldest = &score
		}
		for _, z := range cmd.rows.Val() {
			value, ok := z.Member.(string)
			if !ok {
				return nil, flowread.ErrMalformed
			}
			entry.Rows = append(entry.Rows, flowread.Member{Value: value, Score: z.Score})
		}
		out[i] = entry
	}
	return out, nil
}

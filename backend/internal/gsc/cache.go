package gsc

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Cache is the small slice of Redis the indexing tab needs: answers cached for
// an hour or a day, and counters that enforce the daily inspection allowance
// and the submit rate. A miss is (nil, false, nil).
type Cache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	MGet(ctx context.Context, keys []string) ([][]byte, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Del(ctx context.Context, keys ...string) error
	// Incr adds delta, keeps the counter for ttl and returns the new value.
	Incr(ctx context.Context, key string, delta int64, ttl time.Duration) (int64, error)
}

// RedisCache is the production Cache.
type RedisCache struct{ Client *redis.Client }

// Get reads one key.
func (c RedisCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	value, err := c.Client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read search console cache: %w", err)
	}
	return value, true, nil
}

// MGet reads many keys in one round trip; a missing key is a nil entry.
func (c RedisCache) MGet(ctx context.Context, keys []string) ([][]byte, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	values, err := c.Client.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, fmt.Errorf("read search console cache: %w", err)
	}
	out := make([][]byte, len(values))
	for i, value := range values {
		if text, ok := value.(string); ok {
			out[i] = []byte(text)
		}
	}
	return out, nil
}

// Set stores one key for ttl.
func (c RedisCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if err := c.Client.Set(ctx, key, value, ttl).Err(); err != nil {
		return fmt.Errorf("write search console cache: %w", err)
	}
	return nil
}

// Del removes keys.
func (c RedisCache) Del(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	if err := c.Client.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("clear search console cache: %w", err)
	}
	return nil
}

// Incr atomically adds delta and refreshes the counter's lifetime.
func (c RedisCache) Incr(ctx context.Context, key string, delta int64, ttl time.Duration) (int64, error) {
	pipe := c.Client.TxPipeline()
	incr := pipe.IncrBy(ctx, key, delta)
	pipe.Expire(ctx, key, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, fmt.Errorf("count search console use: %w", err)
	}
	return incr.Val(), nil
}

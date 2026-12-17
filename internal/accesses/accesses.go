// Package accesses counts how often prompts are fetched with prompt_get.
//
// The server can not write to the database, so it adds one to the field of
// the prompt id in the Redis hash Key. A cron job of kik-prompts
// (sync_mcp_accesses) adds those counts to prompts_prompt.mcp_accesses and
// takes them off the hash again. One id sequence spans the central and the
// hub tables, so the id alone names the prompt.
package accesses

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Key is the Redis hash with the counts, by prompt id. kik-prompts reads the
// same key: change both together.
const Key = "mcp_prompt_access"

// timeout bounds how long one count may take.
const timeout = 500 * time.Millisecond

// Counter counts one access of a prompt.
type Counter interface {
	Count(ctx context.Context, id int) error
}

// NopCounter counts nothing: for a server without Redis.
type NopCounter struct{}

func (NopCounter) Count(context.Context, int) error { return nil }

// RedisCounter counts in Redis.
type RedisCounter struct {
	client *redis.Client
}

// NewRedisCounter connects lazily: Redis does not have to be up at startup.
func NewRedisCounter(url string) (*RedisCounter, error) {
	options, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("invalid Redis URL: %w", err)
	}
	return &RedisCounter{redis.NewClient(options)}, nil
}

// Count waits for Redis, for at most timeout.
func (c *RedisCounter) Count(ctx context.Context, id int) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return c.client.HIncrBy(ctx, Key, strconv.Itoa(id), 1).Err()
}

// Close closes the connections to Redis.
func (c *RedisCounter) Close() error {
	return c.client.Close()
}

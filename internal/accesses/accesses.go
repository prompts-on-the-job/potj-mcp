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
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Key is the Redis hash with the counts, by prompt id. kik-prompts reads the
// same key: change both together.
const Key = "mcp_prompt_access"

// timeout bounds how long one count may take in the background.
const timeout = 500 * time.Millisecond

// Counter counts one access of a prompt. Count does not wait for the count to
// be stored, and a count that fails does not fail the caller.
type Counter interface {
	Count(ctx context.Context, id int)
}

// NopCounter counts nothing: for a server without Redis.
type NopCounter struct{}

func (NopCounter) Count(context.Context, int) {}

// RedisCounter counts in Redis, in the background.
type RedisCounter struct {
	client  *redis.Client
	logger  *slog.Logger
	pending sync.WaitGroup
}

// NewRedisCounter connects lazily: Redis does not have to be up at startup.
// Failed counts are logged to logger.
func NewRedisCounter(logger *slog.Logger, url string) (*RedisCounter, error) {
	options, err := redis.ParseURL(url)
	if err != nil {
		return nil, fmt.Errorf("invalid Redis URL: %w", err)
	}
	return &RedisCounter{client: redis.NewClient(options), logger: logger}, nil
}

// Count returns at once. The count keeps the values of ctx, for the log, but
// not its cancellation: it is stored after the request has ended.
func (c *RedisCounter) Count(ctx context.Context, id int) {
	ctx = context.WithoutCancel(ctx)
	c.pending.Go(func() {
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		if err := c.client.HIncrBy(ctx, Key, strconv.Itoa(id), 1).Err(); err != nil {
			c.logger.WarnContext(ctx, "can not count access of prompt", "id", id, "error", err)
		}
	})
}

// Close waits for the counts in progress, then closes the connections to
// Redis.
func (c *RedisCounter) Close() error {
	c.pending.Wait()
	return c.client.Close()
}

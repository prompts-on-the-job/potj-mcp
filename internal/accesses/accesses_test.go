package accesses_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/require"
	"promptsonthejob.nl/mcp/internal/accesses"
)

func TestRedisCounter(t *testing.T) {
	server := miniredis.RunT(t)
	var logged bytes.Buffer
	counter, err := accesses.NewRedisCounter(slog.New(slog.NewTextHandler(&logged, nil)), "redis://"+server.Addr()+"/0")
	require.NoError(t, err)

	// A cancelled request still counts: the count is stored after it ends.
	ctx, cancel := context.WithCancel(context.Background())
	counter.Count(ctx, 42)
	cancel()
	counter.Count(context.Background(), 42)
	counter.Count(context.Background(), 7)
	// Close waits for the counts in progress.
	require.NoError(t, counter.Close())
	require.Equal(t, "2", server.HGet(accesses.Key, "42"))
	require.Equal(t, "1", server.HGet(accesses.Key, "7"))
	require.Empty(t, logged.String())
}

// A failed count is logged; Count does not report it.
func TestRedisCounterDown(t *testing.T) {
	server := miniredis.RunT(t)
	var logged bytes.Buffer
	counter, err := accesses.NewRedisCounter(slog.New(slog.NewTextHandler(&logged, nil)), "redis://"+server.Addr()+"/0")
	require.NoError(t, err)
	server.Close()
	counter.Count(context.Background(), 42)
	require.NoError(t, counter.Close())
	require.Contains(t, logged.String(), "can not count access of prompt")
	require.Contains(t, logged.String(), "id=42")
}

func TestInvalidURL(t *testing.T) {
	_, err := accesses.NewRedisCounter(slog.Default(), "http://example.com")
	require.Error(t, err)
}

func TestNopCounter(t *testing.T) {
	accesses.NopCounter{}.Count(context.Background(), 42)
}

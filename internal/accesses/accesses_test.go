package accesses_test

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/require"
	"promptsonthejob.nl/mcp/internal/accesses"
)

func TestRedisCounter(t *testing.T) {
	server := miniredis.RunT(t)
	counter, err := accesses.NewRedisCounter("redis://" + server.Addr() + "/0")
	require.NoError(t, err)
	defer func() { _ = counter.Close() }()

	ctx := context.Background()
	require.NoError(t, counter.Count(ctx, 42))
	require.NoError(t, counter.Count(ctx, 42))
	require.NoError(t, counter.Count(ctx, 7))
	require.Equal(t, "2", server.HGet(accesses.Key, "42"))
	require.Equal(t, "1", server.HGet(accesses.Key, "7"))
}

func TestRedisCounterDown(t *testing.T) {
	server := miniredis.RunT(t)
	counter, err := accesses.NewRedisCounter("redis://" + server.Addr() + "/0")
	require.NoError(t, err)
	defer func() { _ = counter.Close() }()
	server.Close()
	require.Error(t, counter.Count(context.Background(), 42))
}

func TestInvalidURL(t *testing.T) {
	_, err := accesses.NewRedisCounter("http://example.com")
	require.Error(t, err)
}

func TestNopCounter(t *testing.T) {
	require.NoError(t, accesses.NopCounter{}.Count(context.Background(), 42))
}

package mcpserver_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	"promptsonthejob.nl/mcp/internal/accesses"
	"promptsonthejob.nl/mcp/internal/auth"
	"promptsonthejob.nl/mcp/internal/mcpserver"
	"promptsonthejob.nl/mcp/internal/model"
)

// The link points to the prompt's page in the hub of the organization.
func TestPromptGetLink(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server := mcpserver.NewMCPServer(slog.Default(), promptRepository{}, nil, accesses.NopCounter{}, webURL, nil)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverCtx := auth.WithStdioOrganization(auth.WithStdioScopes(ctx), "den-haag")
	serverSession, err := server.Connect(serverCtx, serverTransport, nil)
	require.NoError(t, err)
	defer func() { _ = serverSession.Close() }()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	defer func() { _ = clientSession.Close() }()

	result, err := clientSession.CallTool(ctx, &mcp.CallToolParams{Name: "prompt_get", Arguments: map[string]any{"id": 42}})
	require.NoError(t, err)
	require.False(t, result.IsError)
	output, ok := result.StructuredContent.(map[string]any)
	require.True(t, ok)
	require.Equal(t, "https://www.example.com/den-haag/apps/prompts/prompt/42/", output["link"])
}

type countingRepository struct{ promptRepository }

// Prompt 404 does not exist.
func (r countingRepository) GetPromptByID(ctx context.Context, organization string, id int) (*model.Prompt, error) {
	if id == 404 {
		return nil, model.ErrNotFound
	}
	return r.promptRepository.GetPromptByID(ctx, organization, id)
}

// counter records the counts. Each Count waits for release, and then reports
// on done; it fails with err.
type counter struct {
	mu      sync.Mutex
	counts  map[int]int
	err     error
	release chan struct{}
	done    chan struct{}
}

func newCounter(err error) *counter {
	return &counter{counts: map[int]int{}, err: err, release: make(chan struct{}), done: make(chan struct{})}
}

func (c *counter) Count(ctx context.Context, id int) error {
	<-c.release
	c.mu.Lock()
	c.counts[id]++
	c.mu.Unlock()
	c.done <- struct{}{}
	// The call has ended: the count must not have been cancelled with it.
	return errors.Join(ctx.Err(), c.err)
}

// Every prompt that is found counts once, without the call waiting for it; a
// missing one does not count, and a failed count is logged.
func TestPromptGetCounts(t *testing.T) {
	for _, countErr := range []error{nil, errors.New("redis down")} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var logged syncBuffer
		c := newCounter(countErr)
		server := mcpserver.NewMCPServer(slog.New(slog.NewTextHandler(&logged, nil)), countingRepository{}, nil, c, webURL, nil)
		serverTransport, clientTransport := mcp.NewInMemoryTransports()
		serverCtx := auth.WithStdioOrganization(auth.WithStdioScopes(ctx), "den-haag")
		serverSession, err := server.Connect(serverCtx, serverTransport, nil)
		require.NoError(t, err)
		client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		clientSession, err := client.Connect(ctx, clientTransport, nil)
		require.NoError(t, err)

		ids := []int{42, 42, 7, 404}
		for _, id := range ids {
			// Returns while the count is still blocked.
			result, err := clientSession.CallTool(ctx, &mcp.CallToolParams{Name: "prompt_get", Arguments: map[string]any{"id": id}})
			require.NoError(t, err)
			require.Equal(t, id == 404, result.IsError)
		}
		_, err = clientSession.CallTool(ctx, &mcp.CallToolParams{Name: "prompt_search", Arguments: map[string]any{"query": ""}})
		require.NoError(t, err)
		close(c.release)
		for range 3 {
			<-c.done
		}
		c.mu.Lock()
		require.Equal(t, map[int]int{42: 2, 7: 1}, c.counts)
		c.mu.Unlock()
		if countErr == nil {
			require.NotContains(t, logged.String(), "can not count")
		} else {
			require.Eventually(t, func() bool {
				return strings.Count(logged.String(), "can not count access of prompt") == 3
			}, time.Second, 10*time.Millisecond)
		}
		_ = clientSession.Close()
		_ = serverSession.Close()
	}
}

// syncBuffer is a bytes.Buffer the goroutines of the counts can write to.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

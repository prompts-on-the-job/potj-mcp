package mcpserver_test

import (
	"context"
	"errors"
	"log/slog"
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
	server := mcpserver.NewMCPServer(slog.Default(), promptRepository{}, nil, accesses.NopCounter{}, webURL)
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

type counter struct {
	counts map[int]int
	err    error
}

func (c *counter) Count(_ context.Context, id int) error {
	c.counts[id]++
	return c.err
}

// Every prompt that is found counts once; a missing one does not count, and a
// failing count does not fail the call.
func TestPromptGetCounts(t *testing.T) {
	for _, countErr := range []error{nil, errors.New("redis down")} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c := &counter{counts: map[int]int{}, err: countErr}
		server := mcpserver.NewMCPServer(slog.Default(), countingRepository{}, nil, c, webURL)
		serverTransport, clientTransport := mcp.NewInMemoryTransports()
		serverCtx := auth.WithStdioOrganization(auth.WithStdioScopes(ctx), "den-haag")
		serverSession, err := server.Connect(serverCtx, serverTransport, nil)
		require.NoError(t, err)
		client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		clientSession, err := client.Connect(ctx, clientTransport, nil)
		require.NoError(t, err)

		for _, id := range []int{42, 42, 7, 404} {
			result, err := clientSession.CallTool(ctx, &mcp.CallToolParams{Name: "prompt_get", Arguments: map[string]any{"id": id}})
			require.NoError(t, err)
			require.Equal(t, id == 404, result.IsError)
		}
		_, err = clientSession.CallTool(ctx, &mcp.CallToolParams{Name: "prompt_search", Arguments: map[string]any{"query": ""}})
		require.NoError(t, err)
		require.Equal(t, map[int]int{42: 2, 7: 1}, c.counts)
		_ = clientSession.Close()
		_ = serverSession.Close()
	}
}

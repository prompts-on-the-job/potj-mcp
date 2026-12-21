package mcpserver_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	"promptsonthejob.nl/mcp/internal/accesses"
	"promptsonthejob.nl/mcp/internal/auth"
	"promptsonthejob.nl/mcp/internal/mcpserver"
	"promptsonthejob.nl/mcp/internal/mcpserver/tools"
	"promptsonthejob.nl/mcp/internal/web"
)

// Kik-OS only offers a tool to its model without asking if it is read-only.
// prompt_create is the only tool that is not: it adds a prompt.
func TestToolAnnotations(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	platform := newWebPlatform(t)
	server := mcpserver.NewMCPServer(slog.Default(), promptRepository{}, nil, accesses.NopCounter{}, webURL, web.NewClient(platform.url))
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(auth.WithStdioScopes(ctx), serverTransport, nil)
	require.NoError(t, err)
	defer func() { _ = serverSession.Close() }()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	defer func() { _ = clientSession.Close() }()

	result, err := clientSession.ListTools(ctx, nil)
	require.NoError(t, err)
	require.Len(t, result.Tools, 5)
	for _, tool := range result.Tools {
		require.True(t, tools.Exists(tool.Name), tool.Name)
		require.NotNil(t, tool.Annotations, tool.Name)
		require.NotNil(t, tool.Annotations.OpenWorldHint, tool.Name)
		require.False(t, *tool.Annotations.OpenWorldHint, tool.Name)
		if tool.Name == tools.PromptCreateTool.Name {
			require.False(t, tool.Annotations.ReadOnlyHint, tool.Name)
			require.NotNil(t, tool.Annotations.DestructiveHint, tool.Name)
			require.False(t, *tool.Annotations.DestructiveHint, tool.Name)
			require.False(t, tool.Annotations.IdempotentHint, tool.Name)
			continue
		}
		require.True(t, tool.Annotations.ReadOnlyHint, tool.Name)
		require.True(t, tool.Annotations.IdempotentHint, tool.Name)
	}
}

// The annotations must be on the wire as JSON, not only in the Go client.
func TestHTTPToolAnnotations(t *testing.T) {
	h := newTestHTTP(t)
	response := h.post(t, modernVersion, h.token(t, auth.ScopePromptRead, "leiden"), "tools/list", nil)
	body := response.Body.String()
	require.Equal(t, 4, strings.Count(body, `"readOnlyHint":true`), body)
	require.Equal(t, 1, strings.Count(body, `"destructiveHint":false`), body)
	require.Equal(t, 5, strings.Count(body, `"openWorldHint":false`), body)
}

package tools_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	"promptsonthejob.nl/mcp/internal/accesses"
	"promptsonthejob.nl/mcp/internal/auth"
	"promptsonthejob.nl/mcp/internal/mcpserver/tools"
	"promptsonthejob.nl/mcp/internal/web"
)

// Without a bearer token nothing is sent to the web platform, even with the
// scope.
func TestPromptCreateNeedsToken(t *testing.T) {
	var called bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	handler := tools.NewTools(slog.Default(), nil, nil, accesses.NopCounter{}, "https://www.example.com", web.NewClient(server.URL))
	req := &mcp.CallToolRequest{Extra: &mcp.RequestExtra{TokenInfo: &sdkauth.TokenInfo{
		Scopes: []string{auth.ScopePromptWrite},
		Extra:  map[string]any{"organization": "leiden", "bearer_token": "not a secret.String"},
	}}}
	_, _, err := handler.PromptCreate(context.Background(), req, tools.PromptCreateInput{Body: "Schrijf een brief"})
	require.EqualError(t, err, "creating prompts needs a signed-in user")
	require.False(t, called)
}

package mcpserver_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"promptsonthejob.nl/mcp/internal/auth"
)

// The SDK leaves out the output schema of a handler that returns any.
func TestHTTPToolOutputSchemas(t *testing.T) {
	h := newTestHTTP(t)
	response := h.post(t, modernVersion, h.token(t, auth.ScopePromptRead, "leiden"), "tools/list", nil)
	body := response.Body.String()
	// The response is JSON, or an event stream with the JSON as data.
	for line := range strings.Lines(body) {
		if data, ok := strings.CutPrefix(line, "data: "); ok {
			body = data
		}
	}
	var message struct {
		Result struct {
			Tools []struct {
				Name         string `json:"name"`
				OutputSchema struct {
					Type       string                     `json:"type"`
					Properties map[string]json.RawMessage `json:"properties"`
				} `json:"outputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &message), body)

	property := map[string]string{
		"prompt_search": "prompts",
		"prompt_get":    "prompt_text",
		"category_list": "categories",
		"tag_list":      "tags",
		"prompt_create": "link",
	}
	require.Len(t, message.Result.Tools, len(property))
	for _, tool := range message.Result.Tools {
		require.Equal(t, "object", tool.OutputSchema.Type, tool.Name)
		require.Contains(t, tool.OutputSchema.Properties, property[tool.Name], tool.Name)
	}
}

package mcpserver_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	"promptsonthejob.nl/mcp/internal/accesses"
	"promptsonthejob.nl/mcp/internal/auth"
	"promptsonthejob.nl/mcp/internal/mcpserver"
	"promptsonthejob.nl/mcp/internal/web"
)

// Personal data, which must never be logged.
const promptBody = "Schrijf een brief aan Jan Jansen, jan@example.com"

// webPlatform is the API of the web platform. It records the requests to make
// a prompt, and answers them with status and payload.
type webPlatform struct {
	url      string
	mu       sync.Mutex
	requests []webRequest
	status   int
	payload  string
}

type webRequest struct {
	authorization string
	body          map[string]any
}

func newWebPlatform(t *testing.T) *webPlatform {
	t.Helper()
	platform := &webPlatform{
		status:  http.StatusCreated,
		payload: `{"id": 12, "title": "Brief", "summary": "Een brief", "tags": ["brief"], "category": "reply", "status": "draft"}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		platform.mu.Lock()
		defer platform.mu.Unlock()
		if r.Method != http.MethodPost || r.URL.Path != "/api/prompts/" {
			http.NotFound(w, r)
			return
		}
		platform.requests = append(platform.requests, webRequest{r.Header.Get("Authorization"), body})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(platform.status)
		_, _ = io.WriteString(w, platform.payload)
	}))
	t.Cleanup(server.Close)
	platform.url = server.URL + "/"
	return platform
}

func (p *webPlatform) answer(status int, payload string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status, p.payload = status, payload
}

// received returns the requests since the previous call.
func (p *webPlatform) received() []webRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	requests := p.requests
	p.requests = nil
	return requests
}

func createCall(arguments map[string]any) map[string]any {
	return map[string]any{"name": "prompt_create", "arguments": arguments}
}

// structured returns the structuredContent of a tools/call response.
func structured(t *testing.T, response *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var message struct {
		Result struct {
			IsError           bool           `json:"isError"`
			StructuredContent map[string]any `json:"structuredContent"`
		} `json:"result"`
	}
	// One event of a stream.
	data, found := strings.CutPrefix(strings.TrimSpace(response.Body.String()), "event: message\ndata: ")
	require.True(t, found, response.Body.String())
	require.NoError(t, json.Unmarshal([]byte(data), &message), response.Body.String())
	require.False(t, message.Result.IsError, response.Body.String())
	return message.Result.StructuredContent
}

// The prompt is made by the web platform with the token of the user.
func TestPromptCreate(t *testing.T) {
	h := newTestHTTP(t)
	writer := h.token(t, auth.ScopePromptWrite, "den-haag")
	for _, arguments := range []map[string]any{
		{"body": promptBody, "title": "Brief"},
		{"body": promptBody},
	} {
		output := structured(t, h.post(t, modernVersion, writer, "tools/call", createCall(arguments)))
		require.Equal(t, map[string]any{
			"id": 12.0, "title": "Brief", "summary": "Een brief", "tags": []any{"brief"},
			"category": "reply", "status": "draft",
			"link": "https://www.example.com/den-haag/apps/prompts/prompt/12/",
		}, output)
		require.Equal(t, []webRequest{{"Bearer " + writer, arguments}}, h.web.received())
	}

	response := h.post(t, modernVersion, writer, "tools/call", createCall(map[string]any{"title": "Brief"}))
	require.Contains(t, response.Body.String(), `"isError":true`)
	require.Empty(t, h.web.received())
}

func TestPromptCreateRefused(t *testing.T) {
	h := newTestHTTP(t)
	writer := h.token(t, auth.ScopePromptWrite, "leiden")
	for _, tc := range []struct {
		status  int
		payload string
		message string
	}{
		{http.StatusBadRequest, `{"error": "title_required", "message": "Give a title.", "fields": ["title"]}`, "Give a title."},
		{http.StatusUnauthorized, `{"error": "unauthorized"}`, "the website did not accept the sign-in: sign in again"},
		{http.StatusForbidden, `{"error": "forbidden", "message": "You may not make prompts in this hub."}`, "You may not make prompts in this hub."},
		{http.StatusNotFound, `<html></html>`, "creating prompts is not available"},
		{http.StatusUnprocessableEntity, `{"error": "privacy", "kinds": ["email", "name"]}`,
			"the prompt contains personal data (email, name): replace it with a placeholder and try again"},
		{http.StatusInternalServerError, `{"message": "Server error"}`, "can not create prompt"},
		{http.StatusCreated, `{}`, "can not create prompt"},
	} {
		h.web.answer(tc.status, tc.payload)
		response := h.post(t, modernVersion, writer, "tools/call", createCall(map[string]any{"body": promptBody}))
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		require.Contains(t, response.Body.String(), `"isError":true`, tc.status)
		message, err := json.Marshal(tc.message)
		require.NoError(t, err)
		require.Contains(t, response.Body.String(), `{"type":"text","text":`+string(message)+`}`, tc.status)
		require.Len(t, h.web.received(), 1)
	}
}

func TestPromptCreateScope(t *testing.T) {
	h := newTestHTTP(t)
	call := createCall(map[string]any{"body": promptBody})
	for _, scope := range []string{"", auth.ScopePromptRead, "prompt:writer"} {
		response := h.post(t, modernVersion, h.token(t, scope, "leiden"), "tools/call", call)
		require.Contains(t, response.Body.String(), `"isError":true`, scope)
		require.Contains(t, response.Body.String(), "insufficient scope: prompt:write required", scope)
	}
	require.Empty(t, h.web.received())
	both := h.token(t, auth.ScopePromptRead+" "+auth.ScopePromptWrite, "leiden")
	structured(t, h.post(t, modernVersion, both, "tools/call", call))
	require.Len(t, h.web.received(), 1)
	// Writing does not give reading.
	response := h.post(t, modernVersion, h.token(t, auth.ScopePromptWrite, "leiden"), "tools/call",
		map[string]any{"name": "prompt_get", "arguments": map[string]any{"id": 1}})
	require.Contains(t, response.Body.String(), "insufficient scope: prompt:read required")
}

// stdio has no token of a user to create a prompt with, so it does not offer
// prompt_create. Over HTTP it is there.
func TestPromptCreateOnlyHTTP(t *testing.T) {
	h := newTestHTTP(t)
	response := h.post(t, modernVersion, h.token(t, auth.ScopePromptRead, "leiden"), "tools/list", nil)
	require.Contains(t, response.Body.String(), `"name":"prompt_create"`)

	platform := newWebPlatform(t)
	for _, client := range []*web.Client{nil, web.NewClient(platform.url)} {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// As runStdio, which passes no web client.
		server := mcpserver.NewMCPServer(slog.Default(), promptRepository{}, nil, accesses.NopCounter{}, webURL, client)
		serverTransport, clientTransport := mcp.NewInMemoryTransports()
		serverSession, err := server.Connect(auth.WithStdioOrganization(auth.WithStdioScopes(ctx), "leiden"), serverTransport, nil)
		require.NoError(t, err)
		defer func() { _ = serverSession.Close() }()
		mcpClient := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
		clientSession, err := mcpClient.Connect(ctx, clientTransport, nil)
		require.NoError(t, err)
		defer func() { _ = clientSession.Close() }()

		list, err := clientSession.ListTools(ctx, nil)
		require.NoError(t, err)
		var names []string
		for _, tool := range list.Tools {
			names = append(names, tool.Name)
		}
		require.Equal(t, client != nil, strings.Contains(fmt.Sprint(names), "prompt_create"), names)

		result, err := clientSession.CallTool(ctx, &mcp.CallToolParams{Name: "prompt_create", Arguments: map[string]any{"body": promptBody}})
		if client == nil {
			require.Error(t, err)
			continue
		}
		// The stdio grant is read-only.
		require.NoError(t, err)
		require.True(t, result.IsError)
		require.Contains(t, fmt.Sprint(result.Content[0]), "insufficient scope: prompt:write required")
	}
	require.Empty(t, platform.received())
}

// The token and the prompt are never logged, also not when the web platform
// fails or echoes them.
func TestPromptCreateLogging(t *testing.T) {
	messages := captureLog(t)
	h := newTestHTTP(t)
	writer := h.token(t, auth.ScopePromptWrite, "leiden")
	echo, err := json.Marshal(map[string]any{"message": "Bearer " + writer + " " + promptBody})
	require.NoError(t, err)
	var logged []map[string]any
	for _, status := range []int{http.StatusInternalServerError, http.StatusBadRequest, http.StatusUnauthorized, http.StatusCreated} {
		h.web.answer(status, string(echo))
		response := h.post(t, modernVersion, writer, "tools/call", createCall(map[string]any{"body": promptBody, "title": "Jan Jansen"}))
		require.Contains(t, response.Body.String(), `"isError":true`)
		logged = append(logged, messages()...)
	}
	output, err := json.Marshal(logged)
	require.NoError(t, err)
	require.Contains(t, string(output), "can not create prompt")
	require.Contains(t, string(output), "web platform refused prompt")
	for _, secret := range []string{writer, strings.SplitN(writer, ".", 3)[2], "Jan Jansen", "jan@example.com"} {
		require.NotContains(t, string(output), secret)
	}
}

// What the web platform would refuse is refused without asking it. It counts
// characters, not bytes.
func TestPromptCreateLimits(t *testing.T) {
	h := newTestHTTP(t)
	writer := h.token(t, auth.ScopePromptWrite, "leiden")
	for _, tc := range []struct {
		arguments map[string]any
		accepted  bool
	}{
		{map[string]any{"body": strings.Repeat("é", 20_000), "title": strings.Repeat("é", 200)}, true},
		{map[string]any{"body": " " + promptBody + "\n", "title": "Een  brief"}, true},
		{map[string]any{"body": ""}, false},
		{map[string]any{"body": " \n\t"}, false},
		{map[string]any{"body": strings.Repeat("x", 20_001)}, false},
		{map[string]any{"body": promptBody, "title": strings.Repeat("x", 201)}, false},
		{map[string]any{"body": promptBody, "title": 12}, false},
	} {
		response := h.post(t, modernVersion, writer, "tools/call", createCall(tc.arguments))
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		received := h.web.received()
		if tc.accepted {
			structured(t, response)
			require.Len(t, received, 1)
			continue
		}
		require.Contains(t, response.Body.String(), `"isError":true`)
		require.Empty(t, received)
	}
	response := h.post(t, modernVersion, writer, "tools/list", nil)
	require.Contains(t, response.Body.String(), `"minLength":1,"maxLength":20000`)
	require.Contains(t, response.Body.String(), `"maxLength":200`)
}

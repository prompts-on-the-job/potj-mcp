package web_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"promptsonthejob.nl/mcp/internal/secret"
	"promptsonthejob.nl/mcp/internal/web"
)

const (
	token = "user-t0ken"
	body  = "Schrijf een brief aan Jan Jansen"
)

// newServer serves handler at /api/prompts/, and fails the test for any
// other request.
func newServer(t *testing.T, handler http.HandlerFunc) *web.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/prompts/" {
			t.Errorf("request for %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	// A trailing slash, as in WEB_URL.
	return web.NewClient(server.URL + "/")
}

func answer(status int, payload string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, payload)
	}
}

func create(t *testing.T, client *web.Client, title string) (*web.Prompt, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return client.CreatePrompt(ctx, secret.New(token), title, body)
}

func TestCreatePrompt(t *testing.T) {
	for _, title := range []string{"", "Brief"} {
		var sent map[string]any
		client := newServer(t, func(w http.ResponseWriter, r *http.Request) {
			require.Equal(t, http.MethodPost, r.Method)
			require.Equal(t, "Bearer "+token, r.Header.Get("Authorization"))
			require.Equal(t, "application/json", r.Header.Get("Content-Type"))
			require.NoError(t, json.NewDecoder(r.Body).Decode(&sent))
			answer(http.StatusCreated, `{"id": 12, "title": "Brief", "summary": "Een brief", "tags": ["brief"], "category": "reply", "status": "draft"}`)(w, r)
		})
		prompt, err := create(t, client, title)
		require.NoError(t, err)
		require.Equal(t, &web.Prompt{ID: 12, Title: "Brief", Summary: "Een brief", Tags: []string{"brief"}, Category: "reply", Status: "draft"}, prompt)
		expected := map[string]any{"body": body}
		if title != "" {
			expected["title"] = title
		}
		require.Equal(t, expected, sent)
	}
}

func TestCreatePromptRefused(t *testing.T) {
	for _, tc := range []struct {
		status  int
		payload string
		message string
	}{
		{http.StatusBadRequest, `{"error": "invalid", "message": "The prompt text is empty.", "fields": ["body"]}`, "The prompt text is empty."},
		{http.StatusBadRequest, `{"error": "title_required", "fields": ["title"]}`, "the prompt is not valid: check title"},
		{http.StatusBadRequest, `{"error": "invalid", "fields": ["<b>", "body"]}`, "the prompt is not valid: check body"},
		{http.StatusBadRequest, `not json`, "the prompt is not valid"},
		{http.StatusBadRequest, `{"message": "line\nbreak"}`, "the prompt is not valid"},
		{http.StatusBadRequest, `{"message": "` + strings.Repeat("x", 301) + `"}`, "the prompt is not valid"},
		{http.StatusUnauthorized, `{"error": "unauthorized", "message": "The token has expired."}`, "the website did not accept the sign-in: sign in again"},
		{http.StatusUnauthorized, ``, "the website did not accept the sign-in: sign in again"},
		{http.StatusForbidden, `{"error": "forbidden", "message": "You may not make prompts in this hub."}`, "You may not make prompts in this hub."},
		{http.StatusForbidden, `{}`, "you may not create prompts"},
		{http.StatusNotFound, `<html>Not found</html>`, "creating prompts is not available"},
		{http.StatusNotFound, `{"message": "something else"}`, "creating prompts is not available"},
		{http.StatusUnprocessableEntity, `{"error": "privacy", "kinds": ["email", "name"]}`,
			"the prompt contains personal data (email, name): replace it with a placeholder and try again"},
		{http.StatusUnprocessableEntity, `{"error": "privacy", "kinds": ["Jan Jansen"]}`,
			"the prompt contains personal data: replace it with a placeholder and try again"},
		{http.StatusUnprocessableEntity, `{"error": "privacy", "message": "The prompt names something that can identify a person: email.", "kinds": ["email"]}`,
			"The prompt names something that can identify a person: email."},
	} {
		_, err := create(t, newServer(t, answer(tc.status, tc.payload)), "")
		var refusal *web.Error
		require.ErrorAs(t, err, &refusal, "%d %s", tc.status, tc.payload)
		require.Equal(t, tc.status, refusal.Status)
		require.Equal(t, tc.message, err.Error())
	}
}

// Other answers are no refusals the user can do something about.
func TestCreatePromptFailed(t *testing.T) {
	for _, handler := range []http.HandlerFunc{
		answer(http.StatusInternalServerError, `{"message": "`+token+`"}`),
		answer(http.StatusOK, `{"id": 1}`),
		answer(http.StatusCreated, `{"id": 0}`),
		answer(http.StatusCreated, `<html>`),
		// A login page, for instance, which gets no token.
		func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/login/", http.StatusFound)
		},
	} {
		_, err := create(t, newServer(t, handler), "")
		require.Error(t, err)
		var refusal *web.Error
		require.False(t, errors.As(err, &refusal), err.Error())
		require.NotContains(t, err.Error(), token)
		require.NotContains(t, err.Error(), body)
	}

	client := web.NewClient("http://127.0.0.1:1/")
	_, err := create(t, client, "")
	require.Error(t, err)
	require.NotContains(t, err.Error(), token)
}

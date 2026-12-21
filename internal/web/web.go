// Package web is the client of the API of the web platform (kik-prompts in
// prompts-on-the-job), which makes prompts for a user. The web platform makes
// the title, summary, tags and category, so this server does not copy that.
package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"promptsonthejob.nl/mcp/internal/secret"
)

const (
	// The web platform asks a model for the title, summary, tags and
	// category, which can take a while.
	timeout         = 90 * time.Second
	maxResponseSize = 1 << 20
	// maxMessageLength limits a message of the web platform that is passed on.
	maxMessageLength = 300
)

// The limits of the web platform, in characters (MAX_BODY and MAX_TITLE in
// prompts/api.py of kik-prompts). It counts them after it trims the body and
// collapses the whitespace in the title.
const (
	MaxBody  = 20_000
	MaxTitle = 200
)

// Error is a refusal of the web platform. Its message can be shown to the
// user: it never contains the token or the prompt.
type Error struct {
	// Status is the HTTP status code of the answer.
	Status  int
	message string
}

func (e *Error) Error() string {
	return e.message
}

// Prompt is a prompt as the web platform made it.
type Prompt struct {
	ID       int      `json:"id"`
	Title    string   `json:"title"`
	Summary  string   `json:"summary"`
	Tags     []string `json:"tags"`
	Category string   `json:"category"`
	Status   string   `json:"status"`
}

// Client makes requests to the web platform with the token of a user.
type Client struct {
	promptsURL string
	http       *http.Client
}

// NewClient returns a client for the web platform with the given base URL.
func NewClient(baseURL string) *Client {
	return &Client{
		promptsURL: strings.TrimRight(baseURL, "/") + "/api/prompts/",
		http: &http.Client{
			Timeout: timeout,
			// A redirect is not an answer of the API, such as a login page.
			// Not following it also keeps the token from going elsewhere.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

type createRequest struct {
	Body  string `json:"body"`
	Title string `json:"title,omitempty"`
}

// errorAnswer is the body of a refusal.
type errorAnswer struct {
	Error   string   `json:"error"`
	Message string   `json:"message"`
	Fields  []string `json:"fields"`
	Kinds   []string `json:"kinds"`
}

// CreatePrompt makes a draft prompt for the user whose token this is. Without
// a title the web platform makes one. A refusal is an *Error; other errors
// are not meant for the user, but neither contains the token or the prompt.
func (c *Client) CreatePrompt(ctx context.Context, token secret.String, title, body string) (*Prompt, error) {
	data, err := json.Marshal(createRequest{Body: body, Title: title})
	if err != nil {
		return nil, fmt.Errorf("can not encode prompt: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.promptsURL, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	// The only place where the token is exposed.
	req.Header.Set("Authorization", "Bearer "+token.Expose())
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode == http.StatusCreated {
		var prompt Prompt
		if err := json.NewDecoder(io.LimitReader(res.Body, maxResponseSize)).Decode(&prompt); err != nil {
			return nil, fmt.Errorf("invalid answer from web platform: %w", err)
		}
		if prompt.ID <= 0 {
			return nil, errors.New("invalid answer from web platform: no id")
		}
		return &prompt, nil
	}

	var answer errorAnswer
	// Not every refusal has a JSON body, such as a 404.
	_ = json.NewDecoder(io.LimitReader(res.Body, maxResponseSize)).Decode(&answer)
	if err := refusal(res.StatusCode, answer); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("web platform answered %s", res.Status)
}

// refusal returns the error for an answer the user can do something about, or
// nil.
func refusal(status int, answer errorAnswer) *Error {
	var message string
	switch status {
	case http.StatusBadRequest:
		message = "the prompt is not valid"
		if fields := identifiers(answer.Fields); len(fields) > 0 {
			message += ": check " + strings.Join(fields, ", ")
		}
		message = passOn(answer.Message, message)
	case http.StatusUnauthorized:
		// Its message is not meant for the user.
		message = "the website did not accept the sign-in: sign in again"
	case http.StatusForbidden:
		message = passOn(answer.Message, "you may not create prompts")
	case http.StatusNotFound:
		message = "creating prompts is not available"
	case http.StatusUnprocessableEntity:
		message = "the prompt contains personal data"
		if kinds := identifiers(answer.Kinds); len(kinds) > 0 {
			message += " (" + strings.Join(kinds, ", ") + ")"
		}
		message = passOn(answer.Message, message+": replace it with a placeholder and try again")
	default:
		return nil
	}
	return &Error{Status: status, message: message}
}

// passOn returns the message of the web platform, which is written for the
// user for a 400, 403 or 422, if it is fit to show; else fallback.
func passOn(message, fallback string) string {
	message = strings.TrimSpace(message)
	if message == "" || utf8.RuneCountInString(message) > maxMessageLength || strings.ContainsFunc(message, isControl) {
		return fallback
	}
	return message
}

func isControl(r rune) bool {
	return r < ' ' || r == 0x7f
}

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_]{0,49}$`)

// identifiers returns the names of fields or kinds of personal data that look
// like one, so nothing else is shown to the user.
func identifiers(names []string) []string {
	var valid []string
	for _, name := range names {
		if identifier.MatchString(name) {
			valid = append(valid, name)
		}
	}
	return valid
}

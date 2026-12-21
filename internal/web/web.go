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
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"promptsonthejob.nl/mcp/internal/metrics"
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
	duration   metric.Float64Histogram
	// The attributes of every measured request: the method and the server,
	// which come from the configuration, so they have a fixed value.
	attributes []attribute.KeyValue
}

// NewClient returns a client for the web platform with the given base URL. It
// creates its instruments, so call it after the global meter provider is set.
func NewClient(baseURL string) *Client {
	promptsURL := strings.TrimRight(baseURL, "/") + "/api/prompts/"
	return &Client{
		promptsURL: promptsURL,
		// Making a prompt asks a model for its properties, so it takes
		// seconds, up to the timeout.
		duration: metrics.NewDurationHistogram(
			"http.client.request.duration", "Duration of requests to the web platform.",
			0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 20, 30, 60, 90),
		attributes: serverAttributes(promptsURL),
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

// serverAttributes returns the server.address and server.port of rawURL, as
// OpenTelemetry's HTTP client conventions have them.
func serverAttributes(rawURL string) []attribute.KeyValue {
	attributes := []attribute.KeyValue{semconv.HTTPRequestMethodPost}
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return attributes
	}
	attributes = append(attributes, semconv.ServerAddress(u.Hostname()))
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	if n, err := strconv.Atoi(port); err == nil {
		attributes = append(attributes, semconv.ServerPort(n))
	}
	return attributes
}

// CreatePrompt makes a draft prompt for the user whose token this is. Without
// a title the web platform makes one. A refusal is an *Error; other errors
// are not meant for the user, but neither contains the token or the prompt.
//
// Each call is measured in http.client.request.duration, with the status code
// of the answer, and an error.type for a refusal (its status code) or a
// failure.
func (c *Client) CreatePrompt(ctx context.Context, token secret.String, title, body string) (*Prompt, error) {
	start := time.Now()
	prompt, status, err := c.createPrompt(ctx, token, title, body)
	attributes := append([]attribute.KeyValue{}, c.attributes...)
	if status != 0 {
		attributes = append(attributes, semconv.HTTPResponseStatusCode(status))
	}
	if errorType := requestErrorType(status, err); errorType != "" {
		attributes = append(attributes, semconv.ErrorTypeKey.String(errorType))
	}
	c.duration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(attributes...))
	return prompt, err
}

// requestErrorType is the error.type of a request: the status code of an
// answer of 400 or more, as OpenTelemetry's HTTP conventions have it, else the
// kind of error, or "" for a success.
func requestErrorType(status int, err error) string {
	switch {
	case status >= http.StatusBadRequest:
		return strconv.Itoa(status)
	case err != nil:
		return metrics.ErrorType(err)
	}
	return ""
}

// createPrompt also returns the status code of the answer, or 0 without one.
func (c *Client) createPrompt(ctx context.Context, token secret.String, title, body string) (*Prompt, int, error) {
	data, err := json.Marshal(createRequest{Body: body, Title: title})
	if err != nil {
		return nil, 0, fmt.Errorf("can not encode prompt: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.promptsURL, bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	// The only place where the token is exposed.
	req.Header.Set("Authorization", "Bearer "+token.Expose())
	res, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode == http.StatusCreated {
		var prompt Prompt
		if err := json.NewDecoder(io.LimitReader(res.Body, maxResponseSize)).Decode(&prompt); err != nil {
			return nil, res.StatusCode, fmt.Errorf("invalid answer from web platform: %w", err)
		}
		if prompt.ID <= 0 {
			return nil, res.StatusCode, errors.New("invalid answer from web platform: no id")
		}
		return &prompt, res.StatusCode, nil
	}

	var answer errorAnswer
	// Not every refusal has a JSON body, such as a 404.
	_ = json.NewDecoder(io.LimitReader(res.Body, maxResponseSize)).Decode(&answer)
	if err := refusal(res.StatusCode, answer); err != nil {
		return nil, res.StatusCode, err
	}
	return nil, res.StatusCode, fmt.Errorf("web platform answered %s", res.Status)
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

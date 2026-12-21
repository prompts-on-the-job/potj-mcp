package secret_test

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
	"promptsonthejob.nl/mcp/internal/secret"
)

const value = "s3cr3t-t0ken"

func TestExpose(t *testing.T) {
	require.Equal(t, value, secret.New(value).Expose())
	require.False(t, secret.New(value).IsEmpty())
	require.Empty(t, secret.String{}.Expose())
	require.True(t, secret.String{}.IsEmpty())
	require.True(t, secret.New("").IsEmpty())
}

func TestStringers(t *testing.T) {
	s := secret.New(value)
	require.Equal(t, secret.Redacted, s.String())
	require.Equal(t, secret.Redacted, s.GoString())
	require.Equal(t, secret.Redacted, s.LogValue().String())
}

type exported struct {
	Token secret.String
}

type unexported struct {
	token secret.String
}

func TestFormat(t *testing.T) {
	s := secret.New(value)
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%10s", "%T"} {
		for _, v := range []any{s, &s, exported{s}, &exported{s}, unexported{s}, &unexported{s}, []secret.String{s}, map[string]any{"token": s}} {
			formatted := fmt.Sprintf(verb, v)
			require.NotContains(t, formatted, value, "%s of %T", verb, v)
		}
	}
	require.Equal(t, secret.Redacted, fmt.Sprintf("%v", s))
	require.Equal(t, "{"+secret.Redacted+"}", fmt.Sprintf("%v", exported{s}))
	err := fmt.Errorf("refused %v", s)
	require.NotContains(t, errors.Unwrap(fmt.Errorf("wrapped: %w", err)).Error(), value)
}

func TestLogValue(t *testing.T) {
	s := secret.New(value)
	var output bytes.Buffer
	for _, handler := range []slog.Handler{slog.NewJSONHandler(&output, nil), slog.NewTextHandler(&output, nil)} {
		logger := slog.New(handler)
		logger.Info("message", "token", s, "pointer", &s, "struct", exported{s}, "hidden", unexported{s},
			"group", slog.GroupValue(slog.Any("token", s)))
		logger.Info("message", slog.Any("map", map[string]any{"token": s}))
	}
	require.NotContains(t, output.String(), value)
	require.Contains(t, output.String(), secret.Redacted)
}

func TestMarshal(t *testing.T) {
	s := secret.New(value)
	for _, v := range []any{s, &s, exported{s}, unexported{s}, map[string]any{"token": s}} {
		data, err := json.Marshal(v)
		require.NoError(t, err)
		require.NotContains(t, string(data), value)
	}
	data, err := json.Marshal(exported{s})
	require.NoError(t, err)
	require.JSONEq(t, `{"Token":"[REDACTED]"}`, string(data))

	text, err := s.MarshalText()
	require.NoError(t, err)
	require.Equal(t, secret.Redacted, string(text))
	data, err = xml.Marshal(exported{s})
	require.NoError(t, err)
	require.Equal(t, "<exported><Token>[REDACTED]</Token></exported>", string(data))
}

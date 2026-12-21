// Package secret keeps values such as bearer tokens out of logs, errors and
// JSON, after the secrecy crate of Rust. Every way to print or marshal a
// String gives [REDACTED]; only Expose returns the value.
package secret

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
)

// Redacted is what a String shows instead of its value.
const Redacted = "[REDACTED]"

// String holds a secret text. The zero value holds an empty one.
type String struct {
	// A pointer, so fmt prints an address, not the text, for a String in an
	// unexported field: fmt can not call the methods of one.
	value *string
}

// New returns a String holding value.
func New(value string) String {
	return String{&value}
}

// Expose returns the secret. Call it only where the value is used, never to
// log or show it.
func (s String) Expose() string {
	if s.value == nil {
		return ""
	}
	return *s.value
}

// IsEmpty reports whether the secret is empty.
func (s String) IsEmpty() bool {
	return s.Expose() == ""
}

// String implements fmt.Stringer.
func (String) String() string {
	return Redacted
}

// GoString implements fmt.GoStringer, for %#v.
func (String) GoString() string {
	return Redacted
}

// Format implements fmt.Formatter, for every verb and flag.
func (String) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, Redacted)
}

// LogValue implements slog.LogValuer.
func (String) LogValue() slog.Value {
	return slog.StringValue(Redacted)
}

// MarshalJSON implements json.Marshaler.
func (String) MarshalJSON() ([]byte, error) {
	return json.Marshal(Redacted)
}

// MarshalText implements encoding.TextMarshaler.
func (String) MarshalText() ([]byte, error) {
	return []byte(Redacted), nil
}

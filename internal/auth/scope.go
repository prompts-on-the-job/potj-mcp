package auth

import (
	"context"
	"fmt"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	ScopePromptRead  = "prompt:read"
	ScopePromptWrite = "prompt:write"
)

// AllScopes lists the supported OAuth scopes, as the protected resource
// metadata advertises them.
var AllScopes = []string{ScopePromptRead, ScopePromptWrite}

// stdioScopes is the grant of the trusted local transport. It is read-only:
// without a user's token nothing can be created.
var stdioScopes = []string{ScopePromptRead}

type stdioScopesKey struct{}

// WithStdioScopes grants the read-only scopes to the trusted local transport.
func WithStdioScopes(ctx context.Context) context.Context {
	return context.WithValue(ctx, stdioScopesKey{}, slices.Clone(stdioScopes))
}

// RequireScope checks the grants on the current request, not at session setup.
func RequireScope(ctx context.Context, req mcp.Request, scope string) error {
	var scopes []string
	if extra := req.GetExtra(); extra != nil {
		if extra.TokenInfo != nil {
			scopes = extra.TokenInfo.Scopes
		}
	} else {
		scopes, _ = ctx.Value(stdioScopesKey{}).([]string)
	}
	if !slices.Contains(scopes, scope) {
		return fmt.Errorf("insufficient scope: %s required", scope)
	}
	return nil
}

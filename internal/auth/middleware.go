package auth

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"promptsonthejob.nl/mcp/internal/secret"
)

// bearerTokenExtraKey is the TokenInfo.Extra key holding the raw token, as a
// secret.String.
const bearerTokenExtraKey = "bearer_token"

// NewTokenVerifier validates the JWT, logs the sub claim, and resolves the
// organization claim for downstream use. It keeps the token itself, for the
// requests to the web platform on behalf of the user (BearerToken). A token without a usable
// organization is still accepted here; Protect refuses it with 403.
func (v *Validator) NewTokenVerifier() sdkauth.TokenVerifier {
	return func(ctx context.Context, token string, req *http.Request) (*sdkauth.TokenInfo, error) {
		parsed, err := v.ValidateToken(ctx, token)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", sdkauth.ErrInvalidToken, err)
		}

		// sub claim is a traceable reference to a real user identity
		// Log the subject (not the token) on every authenticated request for auditablity
		attributes := []any{"sub", parsed.Subject(), "path", req.URL.Path}
		extra := map[string]any{bearerTokenExtraKey: secret.New(token)}
		organization, err := OrganizationFromToken(parsed)
		if err == nil {
			extra[organizationExtraKey] = organization
			// Not in the context yet, which logging.NewHandler uses.
			attributes = append(attributes, "organization", organization)
		}
		slog.InfoContext(ctx, "authenticated request", attributes...)
		if err != nil {
			slog.WarnContext(ctx, "refusing token", "sub", parsed.Subject(), "error", err)
		}

		return &sdkauth.TokenInfo{
			UserID:     parsed.Subject(),
			Scopes:     ExtractScopes(parsed),
			Expiration: parsed.Expiration(),
			Extra:      extra,
		}, nil
	}
}

// Protect authenticates every HTTP request and requires an organization;
// tools enforce their own scopes.
func (v *Validator) Protect(resourceMetadataURL string, next http.Handler) http.Handler {
	verifier := v.NewTokenVerifier()
	sdkMiddleware := sdkauth.RequireBearerToken(verifier, &sdkauth.RequireBearerTokenOptions{
		ResourceMetadataURL: resourceMetadataURL,
	})

	return sdkMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenInfo := sdkauth.TokenInfoFromContext(r.Context())
		var organization string
		if tokenInfo != nil {
			organization, _ = tokenInfo.Extra[organizationExtraKey].(string)
		}
		if !ValidOrganization(organization) {
			http.Error(w, "token has no usable organization", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// BearerToken returns the bearer token of the current request, to make a
// request to the web platform for the user. There is none for stdio.
func BearerToken(req mcp.Request) (secret.String, bool) {
	extra := req.GetExtra()
	if extra == nil || extra.TokenInfo == nil {
		return secret.String{}, false
	}
	token, ok := extra.TokenInfo.Extra[bearerTokenExtraKey].(secret.String)
	if !ok || token.IsEmpty() {
		return secret.String{}, false
	}
	return token, true
}

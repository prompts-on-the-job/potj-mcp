package tools

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"promptsonthejob.nl/mcp/internal/accesses"
	"promptsonthejob.nl/mcp/internal/embeddings"
	"promptsonthejob.nl/mcp/internal/model"
	"promptsonthejob.nl/mcp/internal/web"
)

type Tools struct {
	logger           *slog.Logger
	promptRepository model.PromptRepository
	// embedder is nil if there is no embedding server.
	embedder embeddings.Embedder
	counter  accesses.Counter
	// webURL is the base URL of the web platform, without a trailing slash.
	webURL string
	// web is nil without a user token, as for stdio: then there is no
	// prompt_create.
	web *web.Client
}

// NewTools creates the tools. webURL is the base URL of the web platform, used
// for links to prompts. counter counts the prompts prompt_get returns.
// webClient makes prompts on the web platform for the user of a token; nil
// leaves out prompt_create.
func NewTools(logger *slog.Logger, promptRepository model.PromptRepository, embedder embeddings.Embedder, counter accesses.Counter, webURL string, webClient *web.Client) *Tools {
	return &Tools{
		logger,
		promptRepository,
		embedder,
		counter,
		strings.TrimSuffix(webURL, "/"),
		webClient,
	}
}

// promptLink returns the URL of a prompt on the web platform, in the hub of the
// organization. The slug and id need no escaping: auth only accepts slugs
// matching ^[a-z0-9][a-z0-9-]*$.
func (t *Tools) promptLink(organization string, id int) string {
	return fmt.Sprintf("%s/%s/apps/prompts/prompt/%d/", t.webURL, organization, id)
}

// Exists reports whether Register adds a tool with the given name.
func Exists(name string) bool {
	return slices.Contains([]string{
		PromptSearchTool.Name,
		PromptGetTool.Name,
		CategoryListTool.Name,
		TagListTool.Name,
		PromptCreateTool.Name,
	}, name)
}

// Register adds the tools to the server; prompt_create only with a web
// client. Keep Exists in step with it.
func (t *Tools) Register(server *mcp.Server) {
	mcp.AddTool(server, PromptSearchTool, t.PromptSearch)
	mcp.AddTool(server, PromptGetTool, t.PromptGet)
	mcp.AddTool(server, CategoryListTool, t.CategoryList)
	mcp.AddTool(server, TagListTool, t.TagList)
	if t.web != nil {
		mcp.AddTool(server, PromptCreateTool, t.PromptCreate)
	}
}

// readOnly is the annotation of a tool that only reads prompts. Kik-OS only
// offers a tool to its model without asking if it is read-only.
func readOnly() *mcp.ToolAnnotations {
	closed := false
	return &mcp.ToolAnnotations{
		ReadOnlyHint:   true,
		IdempotentHint: true,
		OpenWorldHint:  &closed,
	}
}

// creates is the annotation of a tool that adds something, without changing
// or removing what is there. Kik-OS asks the user before its model uses it.
func creates() *mcp.ToolAnnotations {
	destructive, closed := false, false
	return &mcp.ToolAnnotations{
		ReadOnlyHint:    false,
		DestructiveHint: &destructive,
		IdempotentHint:  false,
		OpenWorldHint:   &closed,
	}
}

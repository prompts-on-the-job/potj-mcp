package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"promptsonthejob.nl/mcp/internal/auth"
	"promptsonthejob.nl/mcp/internal/web"
)

type PromptCreateInput struct {
	Body  string `json:"body" jsonschema:"the text of the prompt. Use placeholders such as [person] instead of personal data: a prompt with personal data is refused"`
	Title string `json:"title,omitempty" jsonschema:"title of the prompt, at most 200 characters. Leave it out to have the website make one"`
}

type PromptCreateOutput struct {
	ID       int      `json:"id" jsonschema:"id of the new prompt"`
	Title    string   `json:"title" jsonschema:"title of the prompt"`
	Summary  string   `json:"summary" jsonschema:"what the prompt is for, as the website summarized it"`
	Tags     []string `json:"tags" jsonschema:"ids of the tags the website gave the prompt, as returned by tag_list"`
	Category string   `json:"category" jsonschema:"id of the category the website gave the prompt, as returned by category_list"`
	Status   string   `json:"status" jsonschema:"status of the prompt: draft until the user shares it"`
	Link     string   `json:"link" jsonschema:"URL of the prompt on the Prompts on the Job website, where the user can review and share it"`
}

// PromptCreate has the web platform make the prompt with the token of the
// user, so it gets the same title, summary, tags and category as on the
// website. Never log the input: it can contain personal data.
func (t *Tools) PromptCreate(ctx context.Context, req *mcp.CallToolRequest, input PromptCreateInput) (*mcp.CallToolResult, PromptCreateOutput, error) {
	if err := auth.RequireScope(ctx, req, auth.ScopePromptWrite); err != nil {
		return nil, PromptCreateOutput{}, err
	}
	// Register only adds this tool with a web client, which stdio does not
	// have. Stdio has no token either.
	token, ok := auth.BearerToken(req)
	if !ok || t.web == nil {
		return nil, PromptCreateOutput{}, errors.New("creating prompts needs a signed-in user")
	}
	organization, err := auth.Organization(ctx, req)
	if err != nil {
		return nil, PromptCreateOutput{}, err
	}
	if err := checkPromptCreateInput(input); err != nil {
		return nil, PromptCreateOutput{}, err
	}

	prompt, err := t.web.CreatePrompt(ctx, token, input.Title, input.Body)
	var refusal *web.Error
	if errors.As(err, &refusal) {
		t.logger.InfoContext(ctx, "web platform refused prompt", "status", refusal.Status)
		return nil, PromptCreateOutput{}, refusal
	} else if err != nil {
		t.logger.ErrorContext(ctx, "can not create prompt", "error", err)
		return nil, PromptCreateOutput{}, errors.New("can not create prompt")
	}
	t.logger.InfoContext(ctx, "created prompt", "id", prompt.ID)
	output := PromptCreateOutput{
		ID:       prompt.ID,
		Title:    prompt.Title,
		Summary:  prompt.Summary,
		Tags:     append([]string{}, prompt.Tags...),
		Category: prompt.Category,
		Status:   prompt.Status,
		Link:     t.promptLink(organization, prompt.ID),
	}
	return nil, output, nil
}

// checkPromptCreateInput refuses what the web platform would refuse, without
// waiting for it. It counts as the web platform does.
func checkPromptCreateInput(input PromptCreateInput) error {
	body := strings.TrimSpace(input.Body)
	if body == "" {
		return errors.New("the prompt text is empty")
	}
	if utf8.RuneCountInString(body) > web.MaxBody {
		return fmt.Errorf("the prompt text is longer than %d characters", web.MaxBody)
	}
	if utf8.RuneCountInString(strings.Join(strings.Fields(input.Title), " ")) > web.MaxTitle {
		return fmt.Errorf("the title is longer than %d characters", web.MaxTitle)
	}
	return nil
}

// promptCreateSchema is the schema of PromptCreateInput with the limits of the
// web platform, which struct tags can not express.
func promptCreateSchema() *jsonschema.Schema {
	schema, err := jsonschema.For[PromptCreateInput](nil)
	if err != nil {
		panic(err)
	}
	minBody, maxBody, maxTitle := 1, web.MaxBody, web.MaxTitle
	schema.Properties["body"].MinLength = &minBody
	schema.Properties["body"].MaxLength = &maxBody
	schema.Properties["title"].MaxLength = &maxTitle
	return schema
}

var PromptCreateTool = &mcp.Tool{
	Name:  "prompt_create",
	Title: "Save a new prompt",
	Description: "Save a prompt as a private draft of the user on the Prompts on the Job website. " +
		"Only the user sees it, until they review and share it on the website: give them the link. " +
		"The website makes the summary, tags and category, and the title if none is given. " +
		"Every call saves another prompt.",
	InputSchema: promptCreateSchema(),
	Annotations: creates(),
}

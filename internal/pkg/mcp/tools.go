package mcp

import (
	"context"
	"errors"

	"bnn/internal/pkg/aitools"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

var errUnauthenticated = errors.New("пользователь не аутентифицирован")

func registerTools(server *mcp.Server, tools []aitools.Tool) {
	for _, tool := range tools {
		server.AddTool(&mcp.Tool{
			Name:        tool.Name,
			Description: tool.Description,
			InputSchema: tool.InputSchema,
			Annotations: annotations(tool),
		}, toolHandler(tool))
	}
}

func annotations(tool aitools.Tool) *mcp.ToolAnnotations {
	if tool.ReadOnly {
		return &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: lo.ToPtr(false)}
	}

	return &mcp.ToolAnnotations{
		DestructiveHint: lo.ToPtr(tool.Destructive),
		IdempotentHint:  tool.Idempotent,
		OpenWorldHint:   lo.ToPtr(false),
	}
}

func toolHandler(tool aitools.Tool) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		userID, err := userIDFromRequest(req)
		if err != nil {
			return errorResult(err), nil
		}

		text, err := tool.Run(ctx, userID, req.Params.Arguments)
		if err != nil {
			return errorResult(err), nil
		}

		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
	}
}

func errorResult(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
		IsError: true,
	}
}

func userIDFromRequest(req *mcp.CallToolRequest) (uuid.UUID, error) {
	if req.Extra == nil || req.Extra.TokenInfo == nil {
		return uuid.Nil, errUnauthenticated
	}

	userID, err := uuid.FromString(req.Extra.TokenInfo.UserID)
	if err != nil {
		return uuid.Nil, errUnauthenticated
	}

	return userID, nil
}

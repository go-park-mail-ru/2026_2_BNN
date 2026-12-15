package mcp

import (
	"context"
	"net/http"

	"bnn/internal/pkg/auth"
	"bnn/internal/pkg/metrics"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/tags"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const maxRequestBodySize = 1 << 20

func NewHandler(authUC auth.Usecase, notesUC notes.Usecase, tagsUC tags.Usecase, m metrics.MCP) (http.Handler, error) {
	server, err := NewServer(notesUC, tagsUC, m)
	if err != nil {
		return nil, err
	}

	mcpHandler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{
		Stateless:           true,
		JSONResponse:        true,
		MaxRequestBodyBytes: maxRequestBodySize,
	})

	authMiddleware := sdkauth.RequireBearerToken(verifyToken(authUC), &sdkauth.RequireBearerTokenOptions{})

	return authMiddleware(mcpHandler), nil
}

func verifyToken(authUC auth.Usecase) sdkauth.TokenVerifier {
	return func(ctx context.Context, token string, _ *http.Request) (*sdkauth.TokenInfo, error) {
		apiToken, err := authUC.AuthenticateAPIToken(ctx, token)
		if err != nil {
			return nil, sdkauth.ErrInvalidToken
		}

		return &sdkauth.TokenInfo{UserID: apiToken.UserID.String(), Expiration: apiToken.ExpiresAt}, nil
	}
}

package mcp

import (
	"context"
	"time"

	"bnn/internal/pkg/aitools"
	calendarGen "bnn/internal/pkg/calendar/gen"
	"bnn/internal/pkg/metrics"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/tags"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	serverName    = "bnn"
	serverVersion = "1.0.0"

	resultOK     = "ok"
	resultError  = "error"
	resultFailed = "failed"
	unknownTool  = "unknown"
)

func NewServer(notesUC notes.Usecase, tagsUC tags.Usecase, calendar calendarGen.CalendarClient, m metrics.MCP) (*mcp.Server, error) {
	tools, err := aitools.New(notesUC, tagsUC, calendar)
	if err != nil {
		return nil, err
	}

	server := mcp.NewServer(&mcp.Implementation{Name: serverName, Version: serverVersion},
		&mcp.ServerOptions{Instructions: aitools.Instructions})

	registerTools(server, tools)
	registerPrompts(server)
	server.AddReceivingMiddleware(rateLimit(newToolLimiter(), m), toolMetrics(m))

	return server, nil
}

func toolMetrics(m metrics.MCP) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			call, ok := req.(*mcp.CallToolRequest)
			if !ok {
				return next(ctx, method, req)
			}

			start := time.Now()
			res, err := next(ctx, method, req)

			tool, result := call.Params.Name, resultOK
			switch toolRes, isTool := res.(*mcp.CallToolResult); {
			case err != nil || !isTool:
				tool, result = unknownTool, resultFailed
			case toolRes.IsError:
				result = resultError
			}
			m.ObserveToolCall(tool, result, time.Since(start))

			return res, err
		}
	}
}

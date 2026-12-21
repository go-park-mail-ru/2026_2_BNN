package mcp

import (
	"context"
	"fmt"
	"math"
	"time"

	"bnn/internal/pkg/metrics"
	"bnn/internal/pkg/utils/ratelimit"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/time/rate"
)

const (
	toolCallsPerSecond = 1
	toolCallsBurst     = 30
	limiterIdleTTL     = 10 * time.Minute
)

func newToolLimiter() *ratelimit.Limiter {
	return ratelimit.New(rate.Limit(toolCallsPerSecond), toolCallsBurst, limiterIdleTTL)
}

func rateLimit(limiter *ratelimit.Limiter, m metrics.MCP) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			call, ok := req.(*mcp.CallToolRequest)
			if !ok {
				return next(ctx, method, req)
			}

			userID, err := userIDFromRequest(call)
			if err != nil {
				return next(ctx, method, req)
			}

			wait := limiter.Wait(userID)
			if wait == 0 {
				return next(ctx, method, req)
			}

			m.ObserveRateLimited()
			seconds := int(math.Ceil(wait.Seconds()))
			return &mcp.CallToolResult{
				Content: []mcp.Content{&mcp.TextContent{
					Text: fmt.Sprintf("слишком много вызовов подряд: подожди %d с и повтори", seconds),
				}},
				IsError: true,
			}, nil
		}
	}
}

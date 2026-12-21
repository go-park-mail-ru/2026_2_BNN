package llm

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/aitools"
	"bnn/internal/pkg/assistant"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/packages/respjson"
	"github.com/openai/openai-go/v4/shared"
	"github.com/samber/lo"
)

const (
	requestTimeout = 2 * time.Minute
	maxRetries     = 1
	maxErrorDetail = 300

	reasoningField    = "reasoning_content"
	providerDataField = "extra_content"
)

type Client struct {
	httpClient *http.Client
	retries    int
}

func New() *Client {
	return &Client{httpClient: &http.Client{Timeout: requestTimeout}, retries: maxRetries}
}

func (c *Client) Complete(ctx context.Context, req assistant.CompletionRequest, onText func(string) error) (models.AIMessage, error) {
	client := openai.NewClient(
		option.WithAPIKey(req.APIKey),
		option.WithBaseURL(req.BaseURL),
		option.WithHTTPClient(c.httpClient),
		option.WithMaxRetries(c.retries),
	)

	stream := client.Chat.Completions.NewStreaming(ctx, openai.ChatCompletionNewParams{
		Model:    req.Model,
		Messages: toParams(req.System, req.Messages, req.KeepReasoning),
		Tools:    lo.Map(req.Tools, func(t aitools.Tool, _ int) openai.ChatCompletionToolUnionParam { return toTool(t) }),
	})
	defer stream.Close()

	var acc openai.ChatCompletionAccumulator
	var reasoning strings.Builder
	providerData := make(map[int64]string)
	for stream.Next() {
		chunk := stream.Current()
		if !acc.AddChunk(chunk) {
			slog.WarnContext(ctx, "AI provider sent a broken stream chunk", "model", req.Model)
			return models.AIMessage{}, models.ErrAIProviderDown
		}
		if len(chunk.Choices) == 0 {
			continue
		}

		delta := chunk.Choices[0].Delta
		if req.KeepReasoning {
			reasoning.WriteString(fieldText(delta.JSON.ExtraFields[reasoningField]))
		}
		for _, call := range delta.ToolCalls {
			if raw := rawObject(call.JSON.ExtraFields[providerDataField]); raw != "" {
				providerData[call.Index] = raw
			}
		}
		if delta.Content == "" {
			continue
		}
		if err := onText(delta.Content); err != nil {
			return models.AIMessage{}, err
		}
	}
	if err := stream.Err(); err != nil {
		return models.AIMessage{}, providerError(ctx, err)
	}
	if len(acc.Choices) == 0 {
		slog.WarnContext(ctx, "AI provider returned no choices", "model", req.Model)
		return models.AIMessage{}, models.ErrAIProviderDown
	}

	msg := acc.Choices[0].Message
	if msg.Content == "" && len(msg.ToolCalls) == 0 {
		slog.WarnContext(ctx, "AI provider returned an empty answer", "model", req.Model)
		return models.AIMessage{}, models.ErrAIProviderDown
	}

	reply := models.AIMessage{Role: "assistant", Content: msg.Content, Reasoning: reasoning.String()}
	for i, call := range msg.ToolCalls {
		reply.ToolCalls = append(reply.ToolCalls, models.AIToolCall{
			ID:           call.ID,
			Name:         call.Function.Name,
			Arguments:    call.Function.Arguments,
			ProviderData: providerData[int64(i)],
		})
	}

	return reply, nil
}

func fieldText(field respjson.Field) string {
	var text string
	if json.Unmarshal([]byte(field.Raw()), &text) != nil {
		return ""
	}

	return text
}

func rawObject(field respjson.Field) string {
	raw := field.Raw()
	if !strings.HasPrefix(raw, "{") || !json.Valid([]byte(raw)) {
		return ""
	}

	return raw
}

func toParams(system string, history []models.AIMessage, keepReasoning bool) []openai.ChatCompletionMessageParamUnion {
	params := make([]openai.ChatCompletionMessageParamUnion, 0, len(history)+1)
	params = append(params, openai.SystemMessage(system))

	for _, m := range history {
		switch m.Role {
		case "user":
			params = append(params, openai.UserMessage(m.Content))
		case "tool":
			params = append(params, openai.ToolMessage(m.Content, m.ToolCallID))
		case "assistant":
			params = append(params, assistantParam(m, keepReasoning))
		}
	}

	return params
}

func assistantParam(m models.AIMessage, keepReasoning bool) openai.ChatCompletionMessageParamUnion {
	msg := openai.ChatCompletionAssistantMessageParam{}
	if m.Content != "" {
		msg.Content.OfString = openai.String(m.Content)
	}
	if keepReasoning {
		msg.SetExtraFields(map[string]any{reasoningField: m.Reasoning})
	}
	if len(m.ToolCalls) == 0 {
		return openai.ChatCompletionMessageParamUnion{OfAssistant: &msg}
	}

	msg.ToolCalls = lo.Map(m.ToolCalls, func(c models.AIToolCall, _ int) openai.ChatCompletionMessageToolCallUnionParam {
		call := openai.ChatCompletionMessageFunctionToolCallParam{
			ID:       c.ID,
			Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{Name: c.Name, Arguments: c.Arguments},
		}
		if c.ProviderData != "" {
			call.SetExtraFields(map[string]any{providerDataField: json.RawMessage(c.ProviderData)})
		}
		return openai.ChatCompletionMessageToolCallUnionParam{OfFunction: &call}
	})

	return openai.ChatCompletionMessageParamUnion{OfAssistant: &msg}
}

func toTool(t aitools.Tool) openai.ChatCompletionToolUnionParam {
	var params shared.FunctionParameters
	raw, _ := json.Marshal(t.InputSchema)
	_ = json.Unmarshal(raw, &params)
	dropNullTypes(map[string]any(params))

	return openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
		Name:        t.Name,
		Description: openai.String(t.Description),
		Parameters:  params,
	})
}

func dropNullTypes(node any) {
	switch v := node.(type) {
	case map[string]any:
		if types, ok := v["type"].([]any); ok {
			rest := lo.Without(types, any("null"))
			if len(rest) == 1 {
				v["type"] = rest[0]
			}
		}
		for _, child := range v {
			dropNullTypes(child)
		}
	case []any:
		for _, child := range v {
			dropNullTypes(child)
		}
	}
}

func providerError(ctx context.Context, err error) error {
	var apiErr *openai.Error
	if !errors.As(err, &apiErr) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.WarnContext(ctx, "AI provider request failed", "error", err)
		return models.ErrAIProviderDown
	}

	switch apiErr.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return models.ErrAIKeyInvalid
	case http.StatusPaymentRequired:
		return models.ErrAINoCredits
	case http.StatusTooManyRequests:
		return models.ErrAIRateLimited
	case http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity:
		slog.WarnContext(ctx, "AI provider rejected the request", "status", apiErr.StatusCode, "detail", errorDetail(apiErr))
		return models.ErrAIRequestRejected
	default:
		slog.WarnContext(ctx, "AI provider answered with an error", "status", apiErr.StatusCode, "detail", errorDetail(apiErr))
		return models.ErrAIProviderDown
	}
}

func errorDetail(apiErr *openai.Error) string {
	detail := []rune(lo.CoalesceOrEmpty(apiErr.Message, apiErr.RawJSON()))
	if len(detail) > maxErrorDetail {
		detail = detail[:maxErrorDetail]
	}

	return string(detail)
}

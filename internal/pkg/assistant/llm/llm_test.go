package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/aitools"
	"bnn/internal/pkg/assistant"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var toolChunks = []string{
	`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"role":"assistant","tool_calls":[{"index":0,"id":"call_2","type":"function","function":{"name":"add_blocks","arguments":""}}]}}]}`,
	`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"note_id\":"}}]}}]}`,
	`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"n1\"}"}}]}}]}`,
	`{"id":"c1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
}

var textChunks = []string{
	`{"id":"c2","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"role":"assistant","content":"Гот"}}]}`,
	`{"id":"c2","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"content":"ово"}}]}`,
	`{"id":"c2","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}`,
}

func sseBody(chunks ...string) string {
	var b strings.Builder
	for _, c := range chunks {
		b.WriteString("data: " + c + "\n\n")
	}
	b.WriteString("data: [DONE]\n\n")
	return b.String()
}

func ignoreText(string) error { return nil }

type captured struct {
	path string
	auth string
	body map[string]any
}

func newServer(t *testing.T, status int, reply string, got *captured) *httptest.Server {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if got != nil {
			got.path = r.URL.Path
			got.auth = r.Header.Get("Authorization")
			require.NoError(t, json.Unmarshal(raw, &got.body))
		}
		if status == http.StatusOK {
			w.Header().Set("Content-Type", "text/event-stream")
		} else {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(server.Close)
	return server
}

func newClient(server *httptest.Server) *Client {
	return &Client{httpClient: server.Client(), retries: 0}
}

func testRequest(baseURL string) assistant.CompletionRequest {
	return assistant.CompletionRequest{
		BaseURL: baseURL,
		APIKey:  "sk-test",
		Model:   "gpt-6-luna",
		System:  "ты помощник",
		Messages: []models.AIMessage{
			{Role: "user", Content: "что в заметке?"},
			{Role: "assistant", ToolCalls: []models.AIToolCall{{ID: "call_1", Name: "get_note", Arguments: `{"note_id":"n1"}`}}},
			{Role: "tool", Content: "# План", ToolCallID: "call_1"},
			{Role: "assistant", Content: "Там план."},
			{Role: "user", Content: "допиши пункт"},
		},
		Tools: []aitools.Tool{{
			Name:        "get_note",
			Description: "Читает заметку",
			InputSchema: &jsonschema.Schema{Type: "object", Required: []string{"note_id"}, Properties: map[string]*jsonschema.Schema{
				"note_id": {Type: "string"},
				"items":   {Types: []string{"null", "array"}, Items: &jsonschema.Schema{Type: "string"}},
			}},
		}},
	}
}

func TestComplete(t *testing.T) {
	var got captured
	server := newServer(t, http.StatusOK, sseBody(toolChunks...), &got)

	reply, err := newClient(server).Complete(context.Background(), testRequest(server.URL+"/v1"), ignoreText)
	require.NoError(t, err)

	assert.Equal(t, models.AIMessage{
		Role:      "assistant",
		ToolCalls: []models.AIToolCall{{ID: "call_2", Name: "add_blocks", Arguments: `{"note_id":"n1"}`}},
	}, reply)

	assert.Equal(t, "/v1/chat/completions", got.path)
	assert.Equal(t, "Bearer sk-test", got.auth)
	assert.Equal(t, "gpt-6-luna", got.body["model"])
	assert.Equal(t, true, got.body["stream"])

	messages := got.body["messages"].([]any)
	roles := make([]string, 0, len(messages))
	for _, m := range messages {
		roles = append(roles, m.(map[string]any)["role"].(string))
	}
	assert.Equal(t, []string{"system", "user", "assistant", "tool", "assistant", "user"}, roles)

	call := messages[2].(map[string]any)["tool_calls"].([]any)[0].(map[string]any)
	assert.Equal(t, "call_1", call["id"])
	assert.Equal(t, "get_note", call["function"].(map[string]any)["name"])
	assert.Equal(t, "call_1", messages[3].(map[string]any)["tool_call_id"])

	tool := got.body["tools"].([]any)[0].(map[string]any)["function"].(map[string]any)
	assert.Equal(t, "get_note", tool["name"])
	assert.Equal(t, []any{"note_id"}, tool["parameters"].(map[string]any)["required"])
	assert.Equal(t, "array", tool["parameters"].(map[string]any)["properties"].(map[string]any)["items"].(map[string]any)["type"])
}

func TestCompleteText(t *testing.T) {
	server := newServer(t, http.StatusOK, sseBody(textChunks...), nil)

	var parts []string
	reply, err := newClient(server).Complete(context.Background(), testRequest(server.URL), func(text string) error {
		parts = append(parts, text)
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, models.AIMessage{Role: "assistant", Content: "Готово"}, reply)
	assert.Equal(t, []string{"Гот", "ово"}, parts)
}

func TestCompleteStopsOnTextError(t *testing.T) {
	server := newServer(t, http.StatusOK, sseBody(textChunks...), nil)
	errGone := errors.New("client is gone")

	_, err := newClient(server).Complete(context.Background(), testRequest(server.URL), func(string) error { return errGone })
	assert.ErrorIs(t, err, errGone)
}

func TestCompleteErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"bad key", http.StatusUnauthorized, `{"error":{"message":"bad key"}}`, models.ErrAIKeyInvalid},
		{"no access", http.StatusForbidden, `{"error":{"message":"forbidden"}}`, models.ErrAIKeyInvalid},
		{"no credits", http.StatusPaymentRequired, `{"error":{"message":"pay"}}`, models.ErrAINoCredits},
		{"rate limit", http.StatusTooManyRequests, `{"error":{"message":"slow down"}}`, models.ErrAIRateLimited},
		{"bad model", http.StatusBadRequest, `{"error":{"message":"no such model"}}`, models.ErrAIRequestRejected},
		{"not found", http.StatusNotFound, `{"error":{"message":"no route"}}`, models.ErrAIRequestRejected},
		{"provider down", http.StatusInternalServerError, `{"error":{"message":"oops"}}`, models.ErrAIProviderDown},
		{"no choices", http.StatusOK, sseBody(`{"id":"1","object":"chat.completion.chunk","created":1,"model":"m","choices":[]}`), models.ErrAIProviderDown},
		{"broken stream", http.StatusOK, sseBody(textChunks[0], `{"id":"other","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"content":"x"}}]}`), models.ErrAIProviderDown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newServer(t, tt.status, tt.body, nil)

			_, err := newClient(server).Complete(context.Background(), testRequest(server.URL), ignoreText)
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestCompleteNetworkError(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	server.Close()

	_, err := newClient(server).Complete(context.Background(), testRequest(server.URL), ignoreText)
	assert.ErrorIs(t, err, models.ErrAIProviderDown)
}

func TestCompleteCanceled(t *testing.T) {
	server := newServer(t, http.StatusOK, sseBody(toolChunks...), nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := newClient(server).Complete(ctx, testRequest(server.URL), ignoreText)
	assert.ErrorIs(t, err, context.Canceled)
}

func TestNew(t *testing.T) {
	c := New()
	assert.Equal(t, maxRetries, c.retries)
	assert.Equal(t, requestTimeout, c.httpClient.Timeout)
}

func TestDropNullTypes(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"items": map[string]any{"type": []any{"null", "array"}, "items": map[string]any{"type": "string"}},
			"color": map[string]any{"type": []any{"string", "integer"}},
		},
	}

	dropNullTypes(schema)

	props := schema["properties"].(map[string]any)
	assert.Equal(t, "array", props["items"].(map[string]any)["type"])
	assert.Equal(t, []any{"string", "integer"}, props["color"].(map[string]any)["type"])
}

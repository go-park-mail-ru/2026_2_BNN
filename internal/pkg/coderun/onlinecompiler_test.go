package coderun

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func providerResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestLanguageID(t *testing.T) {
	for id, names := range map[int][]string{
		71: {"Python", "python3", " py "},
		63: {"javascript", "JS", "node", "nodejs", "Node.js"},
		60: {"go", "Golang"},
		54: {"C++", "cpp", "cxx"},
		0:  {"", "ruby", "typescript"},
	} {
		for _, name := range names {
			require.Equal(t, id, languageID(name), name)
		}
	}
}

func TestSubmit(t *testing.T) {
	token := uuid.NewV4()
	client := newOnlineCompiler("test-key")
	const source = "if True:\n    print(input())\n"
	const stdin = "  Привет!\n"
	client.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "https://api.onlinecompiler.io/api/judge0/submissions?base64_encoded=true", r.URL.String())
		require.Equal(t, "test-key", r.Header.Get("X-Auth-Token"))
		require.Equal(t, "application/json", r.Header.Get("Content-Type"))

		var payload map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
		require.Equal(t, map[string]any{
			"language_id":     float64(71),
			"source_code":     base64.StdEncoding.EncodeToString([]byte(source)),
			"stdin":           base64.StdEncoding.EncodeToString([]byte(stdin)),
			"wall_time_limit": float64(10),
		}, payload)
		return providerResponse(201, `{"token":"`+token.String()+`"}`), nil
	})

	got, err := client.submit(t.Context(), 71, source, stdin)
	require.NoError(t, err)
	require.Equal(t, token, got)
}

func TestResult(t *testing.T) {
	token := uuid.NewV4()
	client := newOnlineCompiler("test-key")
	client.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodGet, r.Method)
		require.Equal(t, "/api/judge0/submissions/"+token.String(), r.URL.Path)
		require.Equal(t, "true", r.URL.Query().Get("base64_encoded"))
		require.ElementsMatch(t, []string{"status", "stdout", "stderr", "compile_output", "time"},
			strings.Split(r.URL.Query().Get("fields"), ","))
		require.Equal(t, "test-key", r.Header.Get("X-Auth-Token"))
		return providerResponse(200, `{"status":{"id":3},"stdout":"NDIK","stderr":"ZXJy","compile_output":"Y2M=","time":"0.02"}`), nil
	})

	got, err := client.result(t.Context(), token)
	require.NoError(t, err)
	require.Equal(t, 3, got.Status.ID)
	require.Equal(t, "42\n", string(got.Stdout))
	require.Equal(t, "err", string(got.Stderr))
	require.Equal(t, "cc", string(got.CompileOutput))
	require.Equal(t, "0.02", got.Time)
}

func TestInvalidProviderReply(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"missing token", 201, "{}"},
		{"invalid token", 201, `{"token":"bad"}`},
		{"nil token", 201, `{"token":"00000000-0000-0000-0000-000000000000"}`},
		{"missing status", 200, "{}"},
		{"unknown status", 200, `{"status":{"id":15}}`},
		{"invalid base64", 200, `{"status":{"id":3},"stdout":"%"}`},
		{"broken JSON", 200, "{"},
		{"oversized", 200, `{"status":{"id":3}}` + strings.Repeat(" ", 1<<20)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newOnlineCompiler("test-key")
			client.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				return providerResponse(tc.status, tc.body), nil
			})
			if tc.status == http.StatusCreated {
				_, err := client.submit(t.Context(), 71, "print(42)", "")
				require.Error(t, err)
			} else {
				_, err := client.result(t.Context(), uuid.NewV4())
				require.Error(t, err)
			}
		})
	}
}

func TestProviderRedirectAndCancellation(t *testing.T) {
	client := newOnlineCompiler("test-key")
	client.http.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if err := r.Context().Err(); err != nil {
			return nil, err
		}
		require.Equal(t, "api.onlinecompiler.io", r.URL.Host)
		res := providerResponse(307, "")
		res.Header.Set("Location", "https://example.com/")
		return res, nil
	})
	_, err := client.submit(t.Context(), 71, "print(42)", "")
	var apiErr *upstreamError
	require.ErrorAs(t, err, &apiErr)
	require.Equal(t, 307, apiErr.status)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = client.result(ctx, uuid.NewV4())
	require.ErrorIs(t, err, context.Canceled)
}

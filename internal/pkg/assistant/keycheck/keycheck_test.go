package keycheck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"bnn/internal/models"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
)

func TestCheckKey(t *testing.T) {
	tests := []struct {
		name   string
		status int
		want   error
	}{
		{"ok", http.StatusOK, nil},
		{"gemini bad key", http.StatusBadRequest, models.ErrAIKeyInvalid},
		{"bad key", http.StatusUnauthorized, models.ErrAIKeyInvalid},
		{"no access", http.StatusForbidden, models.ErrAIKeyInvalid},
		{"rate limit", http.StatusTooManyRequests, models.ErrAIProviderDown},
		{"provider error", http.StatusInternalServerError, models.ErrAIProviderDown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotPath, gotAuth string
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotAuth = r.Header.Get("Authorization")
				w.WriteHeader(tt.status)
			}))
			defer server.Close()

			checker := &Checker{client: server.Client()}
			err := checker.CheckKey(context.Background(), lo.Must(url.JoinPath(server.URL, "v1")), "models", "sk-test")

			assert.ErrorIs(t, err, tt.want)
			assert.Equal(t, "/v1/models", gotPath)
			assert.Equal(t, "Bearer sk-test", gotAuth)
		})
	}
}

func TestCheckKeyProviderDown(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	server.Close()

	err := New().CheckKey(context.Background(), server.URL, "models", "sk-test")
	assert.ErrorIs(t, err, models.ErrAIProviderDown)
}

func TestCheckKeyBadURL(t *testing.T) {
	err := New().CheckKey(context.Background(), "://bad", "models", "sk-test")
	assert.Error(t, err)
	assert.NotErrorIs(t, err, models.ErrAIProviderDown)
}

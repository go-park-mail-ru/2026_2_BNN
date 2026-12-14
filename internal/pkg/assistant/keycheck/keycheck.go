package keycheck

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"bnn/internal/models"
)

const requestTimeout = 10 * time.Second

type Checker struct {
	client *http.Client
}

func New() *Checker {
	return &Checker{client: &http.Client{Timeout: requestTimeout}}
}

func (c *Checker) CheckKey(ctx context.Context, baseURL, path, apiKey string) error {
	endpoint, err := url.JoinPath(baseURL, path)
	if err != nil {
		return fmt.Errorf("build provider url: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("build provider request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := c.client.Do(req)
	if err != nil {
		slog.WarnContext(ctx, "AI provider request failed", "url", endpoint, "error", err)
		return models.ErrAIProviderDown
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
		return models.ErrAIKeyInvalid
	default:
		slog.WarnContext(ctx, "AI provider answered with an error", "url", endpoint, "status", resp.StatusCode)
		return models.ErrAIProviderDown
	}
}

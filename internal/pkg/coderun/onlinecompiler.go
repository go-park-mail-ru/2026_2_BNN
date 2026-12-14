package coderun

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	uuid "github.com/satori/go.uuid"
)

const (
	submissionsURL = "https://api.onlinecompiler.io/api/judge0/submissions"
	maxReplyBytes  = 1 << 20
)

type onlineCompiler struct {
	key  string
	http *http.Client
}

type submitRequest struct {
	LanguageID    int    `json:"language_id"`
	SourceCode    []byte `json:"source_code"`
	Stdin         []byte `json:"stdin,omitempty"`
	WallTimeLimit int    `json:"wall_time_limit"`
}

type submission struct {
	Status struct {
		ID int `json:"id"`
	} `json:"status"`
	Stdout        []byte `json:"stdout"`
	Stderr        []byte `json:"stderr"`
	CompileOutput []byte `json:"compile_output"`
	Time          string `json:"time"`
}

type upstreamError struct {
	status     int
	retryAfter int
}

func (e *upstreamError) Error() string {
	return fmt.Sprintf("OnlineCompiler returned HTTP %d", e.status)
}

func newOnlineCompiler(key string) *onlineCompiler {
	return &onlineCompiler{
		key: key,
		http: &http.Client{
			Timeout: 8 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *onlineCompiler) submit(ctx context.Context, languageID int, source, stdin string) (uuid.UUID, error) {
	data, err := json.Marshal(submitRequest{
		LanguageID:    languageID,
		SourceCode:    []byte(source),
		Stdin:         []byte(stdin),
		WallTimeLimit: 5,
	})
	if err != nil {
		return uuid.Nil, err
	}

	var created struct {
		Token string `json:"token"`
	}
	err = c.request(ctx, http.MethodPost, submissionsURL+"?base64_encoded=true",
		bytes.NewReader(data), http.StatusCreated, &created)
	if err != nil {
		return uuid.Nil, err
	}

	token, err := uuid.FromString(created.Token)
	if err != nil || token == uuid.Nil {
		return uuid.Nil, errors.New("OnlineCompiler returned an invalid submission token")
	}
	return token, nil
}

func (c *onlineCompiler) result(ctx context.Context, token uuid.UUID) (submission, error) {
	endpoint := submissionsURL + "/" + token.String() +
		"?base64_encoded=true&fields=status,stdout,stderr,compile_output,time"
	var result submission
	err := c.request(ctx, http.MethodGet, endpoint, nil, http.StatusOK, &result)
	if err == nil && (result.Status.ID < 1 || result.Status.ID > 14) {
		err = errors.New("OnlineCompiler returned an invalid submission status")
	}
	return result, err
}

func (c *onlineCompiler) request(ctx context.Context, method, endpoint string, body io.Reader, expected int, target any) error {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("X-Auth-Token", c.key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != expected {
		retryAfter, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return &upstreamError{status: resp.StatusCode, retryAfter: max(0, retryAfter)}
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxReplyBytes+1))
	if err != nil {
		return err
	}
	if len(raw) > maxReplyBytes {
		return errors.New("OnlineCompiler response too large")
	}
	return json.Unmarshal(raw, target)
}

func languageID(language string) int {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "python", "python3", "py":
		return 71
	case "javascript", "js", "node", "nodejs", "node.js":
		return 63
	case "go", "golang":
		return 60
	case "c++", "cpp", "cxx":
		return 54
	default:
		return 0
	}
}

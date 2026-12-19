package calendar

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"bnn/internal/pkg/calendar/repo/postgres"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
)

type pushHTTPClientFunc func(*http.Request) (*http.Response, error)

func (f pushHTTPClientFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

func newTestPushSender(t *testing.T, client pushHTTPClientFunc) *PushSender {
	t.Helper()
	privateKey, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	encoding := base64.RawURLEncoding
	sender, err := NewPushSender(encoding.EncodeToString(privateKey.PublicKey().Bytes()),
		encoding.EncodeToString(privateKey.Bytes()), "push@example.com")
	require.NoError(t, err)
	sender.options.HTTPClient = client
	return sender
}

func testPushKeys(t *testing.T) (string, string) {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	auth := make([]byte, pushAuthSize)
	_, err = rand.Read(auth)
	require.NoError(t, err)
	return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(auth)
}

func TestPushSenderSendsEncryptedRequest(t *testing.T) {
	key, auth := testPushKeys(t)
	job := postgres.PushJob{
		NotificationID: uuid.NewV4().String(),
		NoteID:         uuid.NewV4().String(),
		UserID:         uuid.NewV4().String(),
		Endpoint:       "https://fcm.googleapis.com/fcm/send/calendar-test",
		PublicKey:      key,
		Auth:           auth,
	}
	calls := 0
	sender := newTestPushSender(t, func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, http.MethodPost, req.Method)
		require.Equal(t, job.Endpoint, req.URL.String())
		require.Equal(t, "120", req.Header.Get("TTL"))
		require.Equal(t, strings.ReplaceAll(job.NotificationID, "-", ""), req.Header.Get("Topic"))
		require.Equal(t, "aes128gcm", req.Header.Get("Content-Encoding"))
		require.True(t, strings.HasPrefix(req.Header.Get("Authorization"), "vapid "))
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.NotEmpty(t, body)
		require.NotContains(t, string(body), job.NoteID)
		return &http.Response{
			StatusCode: http.StatusTooManyRequests,
			Header:     http.Header{"Retry-After": {"45"}},
			Body:       http.NoBody,
		}, nil
	})

	response, err := sender.send(t.Context(), job, 2*time.Minute)
	require.NoError(t, err)
	require.Equal(t, 1, calls)
	require.Equal(t, http.StatusTooManyRequests, response.statusCode)
	require.Equal(t, "45", response.retryAfter)
}

func TestPushRetryDelay(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	require.Equal(t, 5*time.Second, pushRetryDelay(1, "", now))
	require.Equal(t, 20*time.Second, pushRetryDelay(3, "1", now))
	require.Equal(t, 45*time.Second, pushRetryDelay(1, "45", now))
	require.Equal(t, 45*time.Second, pushRetryDelay(1, now.Add(45*time.Second).Format(http.TimeFormat), now))
	require.Equal(t, pushJobLifetime, pushRetryDelay(1, "999999", now))
}

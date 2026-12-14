package convert

import (
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProvider(t *testing.T) {
	provider := models.AIProvider{ID: "openai", Name: "OpenAI", KeysURL: "https://platform.openai.com/api-keys"}

	assert.Equal(t, provider, ProviderFromProto(ProviderToProto(provider)))
}

func TestConnection(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	conn := models.AIConnection{UserID: uuid.NewV4(), Provider: "openai", Model: "gpt-6-luna", KeyHint: "abcd", CreatedAt: now, UpdatedAt: now}

	got, err := ConnectionsFromProto([]*gen.Connection{ConnectionToProto(conn)})
	require.NoError(t, err)
	assert.Equal(t, []models.AIConnection{conn}, got)

	_, err = ConnectionsFromProto([]*gen.Connection{{UserId: "bad"}})
	assert.ErrorIs(t, err, models.ErrValidation)
}

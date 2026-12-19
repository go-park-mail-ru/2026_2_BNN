package client

import (
	"context"
	"testing"
	"time"

	"bnn/internal/models"
	assistantgrpc "bnn/internal/pkg/assistant/delivery/grpc"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"
	"bnn/internal/pkg/assistant/mocks"
	"bnn/internal/pkg/utils/grpcutil/grpctest"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"
)

func newClient(t *testing.T) (*Client, *mocks.MockUsecase) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	conn := grpctest.Dial(t, func(server *grpc.Server) {
		gen.RegisterAssistantServer(server, assistantgrpc.NewHandler(uc))
	})
	return NewClient(conn), uc
}

func TestListProviders(t *testing.T) {
	client, uc := newClient(t)
	providers := []models.AIProvider{
		{ID: "openai", Name: "OpenAI", KeysURL: "https://platform.openai.com/api-keys"},
		{ID: "openrouter", Name: "OpenRouter", KeysURL: "https://openrouter.ai/keys"},
	}

	uc.EXPECT().ListProviders(gomock.Any()).Return(providers, nil)

	list, err := client.ListProviders(context.Background())
	require.NoError(t, err)
	assert.Equal(t, providers, list)
}

func TestListProvidersError(t *testing.T) {
	client, uc := newClient(t)
	uc.EXPECT().ListProviders(gomock.Any()).Return(nil, models.ErrValidation)

	_, err := client.ListProviders(context.Background())
	assert.ErrorIs(t, err, models.ErrValidation)
}

func TestConnections(t *testing.T) {
	ctx := context.Background()
	client, uc := newClient(t)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	userID := uuid.NewV4()
	conn := models.AIConnection{UserID: userID, Provider: "openai", Model: "gpt-6-luna", KeyHint: "abcd", CreatedAt: now, UpdatedAt: now}

	uc.EXPECT().ListConnections(gomock.Any(), userID).Return([]models.AIConnection{conn}, nil)
	list, err := client.ListConnections(ctx, userID)
	require.NoError(t, err)
	assert.Equal(t, []models.AIConnection{conn}, list)

	uc.EXPECT().SaveConnection(gomock.Any(), userID, "openai", "sk-12345678", "gpt-6-luna").Return(conn, nil)
	saved, err := client.SaveConnection(ctx, userID, "openai", "sk-12345678", "gpt-6-luna")
	require.NoError(t, err)
	assert.Equal(t, conn, saved)

	uc.EXPECT().DeleteConnection(gomock.Any(), userID, "openai").Return(nil)
	assert.NoError(t, client.DeleteConnection(ctx, userID, "openai"))
}

func TestConnectionsErrors(t *testing.T) {
	ctx := context.Background()
	client, uc := newClient(t)
	userID := uuid.NewV4()

	uc.EXPECT().ListConnections(gomock.Any(), userID).Return(nil, models.ErrValidation)
	_, err := client.ListConnections(ctx, userID)
	assert.ErrorIs(t, err, models.ErrValidation)

	uc.EXPECT().SaveConnection(gomock.Any(), userID, "openai", "sk-12345678", "").Return(models.AIConnection{}, models.ErrAIKeyInvalid)
	_, err = client.SaveConnection(ctx, userID, "openai", "sk-12345678", "")
	assert.ErrorIs(t, err, models.ErrAIKeyInvalid)

	uc.EXPECT().SaveConnection(gomock.Any(), userID, "openai", "sk-12345678", "").Return(models.AIConnection{}, models.ErrAIProviderDown)
	_, err = client.SaveConnection(ctx, userID, "openai", "sk-12345678", "")
	assert.ErrorIs(t, err, models.ErrAIProviderDown)

	uc.EXPECT().DeleteConnection(gomock.Any(), userID, "yandex").Return(models.ErrAIProviderNotFound)
	assert.ErrorIs(t, client.DeleteConnection(ctx, userID, "yandex"), models.ErrAIProviderNotFound)

	uc.EXPECT().DeleteConnection(gomock.Any(), userID, "openai").Return(models.ErrAIConnectionNotFound)
	assert.ErrorIs(t, client.DeleteConnection(ctx, userID, "openai"), models.ErrAIConnectionNotFound)
}

package delivery

import (
	"context"
	"errors"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant/delivery/http/api"
	"bnn/internal/pkg/assistant/mocks"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

var errBroken = errors.New("сломалось")

func TestListAIProviders(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	ctx := ctxutil.WithUserID(context.Background(), uuid.NewV4())
	provider := models.AIProvider{ID: "openai", Name: "OpenAI", KeysURL: "https://platform.openai.com/api-keys"}

	uc.EXPECT().ListProviders(gomock.Any()).Return([]models.AIProvider{provider}, nil)

	resp, err := NewHandler(uc).ListAIProviders(ctx, api.ListAIProvidersRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.ListAIProviders200JSONResponse{{Id: "openai", Name: "OpenAI", KeysUrl: provider.KeysURL}}, resp)
}

func TestListAIProvidersUnauthorized(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))

	resp, err := NewHandler(uc).ListAIProviders(context.Background(), api.ListAIProvidersRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.ListAIProviders401Response{}, resp)
}

func TestListAIProvidersError(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	ctx := ctxutil.WithUserID(context.Background(), uuid.NewV4())
	uc.EXPECT().ListProviders(gomock.Any()).Return(nil, errBroken)

	_, err := NewHandler(uc).ListAIProviders(ctx, api.ListAIProvidersRequestObject{})
	assert.Error(t, err)
}

func TestListAIConnections(t *testing.T) {
	userID := uuid.NewV4()
	ctx := ctxutil.WithUserID(context.Background(), userID)
	now := time.Now().UTC()
	conn := models.AIConnection{UserID: userID, Provider: "openai", Model: "gpt-6-luna", KeyHint: "abcd", CreatedAt: now, UpdatedAt: now}

	t.Run("ok", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().ListConnections(gomock.Any(), userID).Return([]models.AIConnection{conn}, nil)

		resp, err := NewHandler(uc).ListAIConnections(ctx, api.ListAIConnectionsRequestObject{})
		require.NoError(t, err)
		assert.Equal(t, api.ListAIConnections200JSONResponse{toAPIConnection(conn)}, resp)
	})

	t.Run("unauthorized", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))

		resp, err := NewHandler(uc).ListAIConnections(context.Background(), api.ListAIConnectionsRequestObject{})
		require.NoError(t, err)
		assert.Equal(t, api.ListAIConnections401Response{}, resp)
	})

	t.Run("error", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().ListConnections(gomock.Any(), userID).Return(nil, errBroken)

		_, err := NewHandler(uc).ListAIConnections(ctx, api.ListAIConnectionsRequestObject{})
		assert.ErrorIs(t, err, errBroken)
	})
}

func TestSaveAIConnection(t *testing.T) {
	userID := uuid.NewV4()
	conn := models.AIConnection{UserID: userID, Provider: "openai", Model: "gpt-6-luna", KeyHint: "5678"}
	req := api.SaveAIConnectionRequestObject{
		Provider: "openai",
		Body:     &api.SaveAIConnectionJSONRequestBody{ApiKey: "sk-12345678", Model: lo.ToPtr("gpt-6-luna")},
	}

	tests := []struct {
		name   string
		ctx    context.Context
		noCall bool
		err    error
		want   api.SaveAIConnectionResponseObject
	}{
		{name: "ok", ctx: ctxutil.WithUserID(context.Background(), userID), want: api.SaveAIConnection200JSONResponse(toAPIConnection(conn))},
		{name: "unauthorized", ctx: context.Background(), noCall: true, want: api.SaveAIConnection401Response{}},
		{name: "validation", ctx: ctxutil.WithUserID(context.Background(), userID), err: models.ErrValidation, want: api.SaveAIConnection400Response{}},
		{name: "unknown provider", ctx: ctxutil.WithUserID(context.Background(), userID), err: models.ErrAIProviderNotFound, want: api.SaveAIConnection404Response{}},
		{name: "key rejected", ctx: ctxutil.WithUserID(context.Background(), userID), err: models.ErrAIKeyInvalid, want: api.SaveAIConnection422Response{}},
		{name: "provider down", ctx: ctxutil.WithUserID(context.Background(), userID), err: models.ErrAIProviderDown, want: api.SaveAIConnection502Response{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			if !tt.noCall {
				uc.EXPECT().SaveConnection(gomock.Any(), userID, "openai", "sk-12345678", "gpt-6-luna").Return(conn, tt.err)
			}

			resp, err := NewHandler(uc).SaveAIConnection(tt.ctx, req)
			require.NoError(t, err)
			assert.Equal(t, tt.want, resp)
		})
	}

	t.Run("internal error", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().SaveConnection(gomock.Any(), userID, "openai", "sk-12345678", "").Return(models.AIConnection{}, errBroken)

		noModel := api.SaveAIConnectionRequestObject{Provider: "openai", Body: &api.SaveAIConnectionJSONRequestBody{ApiKey: "sk-12345678"}}
		_, err := NewHandler(uc).SaveAIConnection(ctxutil.WithUserID(context.Background(), userID), noModel)
		assert.ErrorIs(t, err, errBroken)
	})
}

func TestDeleteAIConnection(t *testing.T) {
	userID := uuid.NewV4()
	ctx := ctxutil.WithUserID(context.Background(), userID)
	req := api.DeleteAIConnectionRequestObject{Provider: "openai"}

	tests := []struct {
		name string
		err  error
		want api.DeleteAIConnectionResponseObject
	}{
		{name: "ok", want: api.DeleteAIConnection204Response{}},
		{name: "unknown provider", err: models.ErrAIProviderNotFound, want: api.DeleteAIConnection404Response{}},
		{name: "not connected", err: models.ErrAIConnectionNotFound, want: api.DeleteAIConnection404Response{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().DeleteConnection(gomock.Any(), userID, "openai").Return(tt.err)

			resp, err := NewHandler(uc).DeleteAIConnection(ctx, req)
			require.NoError(t, err)
			assert.Equal(t, tt.want, resp)
		})
	}

	t.Run("unauthorized", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))

		resp, err := NewHandler(uc).DeleteAIConnection(context.Background(), req)
		require.NoError(t, err)
		assert.Equal(t, api.DeleteAIConnection401Response{}, resp)
	})

	t.Run("internal error", func(t *testing.T) {
		uc := mocks.NewMockUsecase(gomock.NewController(t))
		uc.EXPECT().DeleteConnection(gomock.Any(), userID, "openai").Return(errBroken)

		_, err := NewHandler(uc).DeleteAIConnection(ctx, req)
		assert.ErrorIs(t, err, errBroken)
	})
}

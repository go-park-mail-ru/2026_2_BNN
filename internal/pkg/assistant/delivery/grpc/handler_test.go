package grpc

import (
	"context"
	"errors"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"
	"bnn/internal/pkg/assistant/mocks"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestListProviders(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	provider := models.AIProvider{ID: "openai", Name: "OpenAI", KeysURL: "https://platform.openai.com/api-keys"}

	uc.EXPECT().ListProviders(gomock.Any()).Return([]models.AIProvider{provider}, nil)

	resp, err := NewHandler(uc).ListProviders(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Len(t, resp.GetProviders(), 1)
	assert.Equal(t, &gen.Provider{Id: "openai", Name: "OpenAI", KeysUrl: provider.KeysURL}, resp.GetProviders()[0])
}

func TestListProvidersError(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	uc.EXPECT().ListProviders(gomock.Any()).Return(nil, errors.New("сломалось"))

	_, err := NewHandler(uc).ListProviders(context.Background(), &emptypb.Empty{})
	assert.Equal(t, codes.Internal, status.Code(err))
}

func TestConnections(t *testing.T) {
	ctx := context.Background()
	userID := uuid.NewV4()
	conn := models.AIConnection{UserID: userID, Provider: "openai", Model: "gpt-6-luna", KeyHint: "abcd"}

	tests := []struct {
		name    string
		prepare func(uc *mocks.MockUsecase)
		call    func(h *Handler) error
		code    codes.Code
	}{
		{
			name: "list ok",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().ListConnections(gomock.Any(), userID).Return([]models.AIConnection{conn}, nil)
			},
			call: func(h *Handler) error {
				resp, err := h.ListConnections(ctx, &gen.ListConnectionsRequest{UserId: userID.String()})
				if err == nil && len(resp.GetConnections()) != 1 {
					return errors.New("want one connection")
				}
				return err
			},
			code: codes.OK,
		},
		{
			name:    "list bad user",
			prepare: func(uc *mocks.MockUsecase) {},
			call: func(h *Handler) error {
				_, err := h.ListConnections(ctx, &gen.ListConnectionsRequest{UserId: "bad"})
				return err
			},
			code: codes.InvalidArgument,
		},
		{
			name: "list error",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().ListConnections(gomock.Any(), userID).Return(nil, errors.New("сломалось"))
			},
			call: func(h *Handler) error {
				_, err := h.ListConnections(ctx, &gen.ListConnectionsRequest{UserId: userID.String()})
				return err
			},
			code: codes.Internal,
		},
		{
			name: "save ok",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().SaveConnection(gomock.Any(), userID, "openai", "sk-12345678", "").Return(conn, nil)
			},
			call: func(h *Handler) error {
				_, err := h.SaveConnection(ctx, &gen.SaveConnectionRequest{UserId: userID.String(), Provider: "openai", ApiKey: "sk-12345678"})
				return err
			},
			code: codes.OK,
		},
		{
			name:    "save bad user",
			prepare: func(uc *mocks.MockUsecase) {},
			call: func(h *Handler) error {
				_, err := h.SaveConnection(ctx, &gen.SaveConnectionRequest{UserId: "bad"})
				return err
			},
			code: codes.InvalidArgument,
		},
		{
			name: "save key rejected",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().SaveConnection(gomock.Any(), userID, "openai", "sk-12345678", "").Return(models.AIConnection{}, models.ErrAIKeyInvalid)
			},
			call: func(h *Handler) error {
				_, err := h.SaveConnection(ctx, &gen.SaveConnectionRequest{UserId: userID.String(), Provider: "openai", ApiKey: "sk-12345678"})
				return err
			},
			code: codes.FailedPrecondition,
		},
		{
			name: "delete ok",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().DeleteConnection(gomock.Any(), userID, "openai").Return(nil)
			},
			call: func(h *Handler) error {
				_, err := h.DeleteConnection(ctx, &gen.DeleteConnectionRequest{UserId: userID.String(), Provider: "openai"})
				return err
			},
			code: codes.OK,
		},
		{
			name:    "delete bad user",
			prepare: func(uc *mocks.MockUsecase) {},
			call: func(h *Handler) error {
				_, err := h.DeleteConnection(ctx, &gen.DeleteConnectionRequest{UserId: "bad"})
				return err
			},
			code: codes.InvalidArgument,
		},
		{
			name: "delete not found",
			prepare: func(uc *mocks.MockUsecase) {
				uc.EXPECT().DeleteConnection(gomock.Any(), userID, "openai").Return(models.ErrAIConnectionNotFound)
			},
			call: func(h *Handler) error {
				_, err := h.DeleteConnection(ctx, &gen.DeleteConnectionRequest{UserId: userID.String(), Provider: "openai"})
				return err
			},
			code: codes.NotFound,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			tt.prepare(uc)

			assert.Equal(t, tt.code, status.Code(tt.call(NewHandler(uc))))
		})
	}
}

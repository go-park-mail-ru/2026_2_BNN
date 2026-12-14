package grpc

import (
	"context"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant"
	"bnn/internal/pkg/assistant/delivery/grpc/convert"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	"github.com/samber/lo"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Handler struct {
	gen.UnimplementedAssistantServer
	uc assistant.Usecase
}

func NewHandler(uc assistant.Usecase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) ListProviders(ctx context.Context, _ *emptypb.Empty) (*gen.ListProvidersResponse, error) {
	list, err := h.uc.ListProviders(ctx)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return &gen.ListProvidersResponse{
		Providers: lo.Map(list, func(p models.AIProvider, _ int) *gen.Provider { return convert.ProviderToProto(p) }),
	}, nil
}

func (h *Handler) ListConnections(ctx context.Context, in *gen.ListConnectionsRequest) (*gen.ListConnectionsResponse, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	list, err := h.uc.ListConnections(ctx, userID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return &gen.ListConnectionsResponse{
		Connections: lo.Map(list, func(c models.AIConnection, _ int) *gen.Connection { return convert.ConnectionToProto(c) }),
	}, nil
}

func (h *Handler) SaveConnection(ctx context.Context, in *gen.SaveConnectionRequest) (*gen.Connection, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	conn, err := h.uc.SaveConnection(ctx, userID, in.GetProvider(), in.GetApiKey(), in.GetModel())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return convert.ConnectionToProto(conn), nil
}

func (h *Handler) DeleteConnection(ctx context.Context, in *gen.DeleteConnectionRequest) (*emptypb.Empty, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	if err := h.uc.DeleteConnection(ctx, userID, in.GetProvider()); err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return &emptypb.Empty{}, nil
}

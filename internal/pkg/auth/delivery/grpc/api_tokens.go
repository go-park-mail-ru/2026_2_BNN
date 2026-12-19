package grpc

import (
	"context"

	"bnn/internal/models"
	"bnn/internal/pkg/auth/delivery/grpc/convert"
	"bnn/internal/pkg/auth/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	"github.com/samber/lo"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (h *Handler) CreateAPIToken(ctx context.Context, in *gen.CreateAPITokenRequest) (*gen.CreateAPITokenResponse, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	apiToken, token, err := h.uc.CreateAPIToken(ctx, userID, in.GetName(), int(in.GetExpiresInDays()))
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return &gen.CreateAPITokenResponse{
		ApiToken: convert.APITokenToProto(apiToken),
		Token:    token,
	}, nil
}

func (h *Handler) ListAPITokens(ctx context.Context, in *gen.UserRequest) (*gen.ListAPITokensResponse, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	tokens, err := h.uc.ListAPITokens(ctx, userID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return &gen.ListAPITokensResponse{
		ApiTokens: lo.Map(tokens, func(t models.APIToken, _ int) *gen.APIToken {
			return convert.APITokenToProto(t)
		}),
	}, nil
}

func (h *Handler) RevokeAPIToken(ctx context.Context, in *gen.RevokeAPITokenRequest) (*emptypb.Empty, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	tokenID, err := grpcconv.ParseUUID(in.GetTokenId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	if err := h.uc.RevokeAPIToken(ctx, userID, tokenID); err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return &emptypb.Empty{}, nil
}

func (h *Handler) AuthenticateAPIToken(ctx context.Context, in *gen.AuthenticateAPITokenRequest) (*gen.APIToken, error) {
	apiToken, err := h.uc.AuthenticateAPIToken(ctx, in.GetToken())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return convert.APITokenToProto(apiToken), nil
}

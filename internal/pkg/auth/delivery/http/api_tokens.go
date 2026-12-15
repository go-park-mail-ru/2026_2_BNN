package delivery

import (
	"context"
	"errors"

	"bnn/internal/models"
	"bnn/internal/pkg/auth/delivery/http/api"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/samber/lo"
)

func (h *Handler) ListAPITokens(ctx context.Context, req api.ListAPITokensRequestObject) (api.ListAPITokensResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.ListAPITokens401Response{}, nil
	}

	tokens, err := h.uc.ListAPITokens(ctx, userID)
	if err != nil {
		return nil, err
	}

	return api.ListAPITokens200JSONResponse(lo.Map(tokens, func(t models.APIToken, _ int) api.APIToken {
		return api.APIToken{
			Id:         t.ID,
			Name:       t.Name,
			CreatedAt:  t.CreatedAt,
			ExpiresAt:  t.ExpiresAt,
			LastUsedAt: t.LastUsedAt,
		}
	})), nil
}

func (h *Handler) CreateAPIToken(ctx context.Context, req api.CreateAPITokenRequestObject) (api.CreateAPITokenResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.CreateAPIToken401Response{}, nil
	}

	apiToken, token, err := h.uc.CreateAPIToken(ctx, userID, req.Body.Name, lo.FromPtr(req.Body.ExpiresInDays))
	if errors.Is(err, models.ErrValidation) {
		return api.CreateAPIToken400Response{}, nil
	}
	if errors.Is(err, models.ErrAPITokenLimit) {
		return api.CreateAPIToken409Response{}, nil
	}
	if err != nil {
		return nil, err
	}

	return api.CreateAPIToken201JSONResponse{
		Id:        apiToken.ID,
		Name:      apiToken.Name,
		Token:     token,
		CreatedAt: apiToken.CreatedAt,
		ExpiresAt: apiToken.ExpiresAt,
	}, nil
}

func (h *Handler) RevokeAPIToken(ctx context.Context, req api.RevokeAPITokenRequestObject) (api.RevokeAPITokenResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.RevokeAPIToken401Response{}, nil
	}

	err := h.uc.RevokeAPIToken(ctx, userID, req.Id)
	if errors.Is(err, models.ErrAPITokenNotFound) {
		return api.RevokeAPIToken404Response{}, nil
	}
	if err != nil {
		return nil, err
	}

	return api.RevokeAPIToken204Response{}, nil
}

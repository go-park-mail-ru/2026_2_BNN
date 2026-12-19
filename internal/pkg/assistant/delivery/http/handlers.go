package delivery

import (
	"context"
	"errors"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant"
	"bnn/internal/pkg/assistant/delivery/http/api"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/samber/lo"
)

type Handler struct {
	uc assistant.Usecase
}

func NewHandler(uc assistant.Usecase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) ListAIProviders(ctx context.Context, _ api.ListAIProvidersRequestObject) (api.ListAIProvidersResponseObject, error) {
	if _, ok := ctxutil.GetUserID(ctx); !ok {
		return api.ListAIProviders401Response{}, nil
	}

	list, err := h.uc.ListProviders(ctx)
	if err != nil {
		return nil, err
	}

	return api.ListAIProviders200JSONResponse(lo.Map(list, func(p models.AIProvider, _ int) api.AIProvider {
		return api.AIProvider{Id: p.ID, Name: p.Name, KeysUrl: p.KeysURL}
	})), nil
}

func (h *Handler) ListAIConnections(ctx context.Context, _ api.ListAIConnectionsRequestObject) (api.ListAIConnectionsResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.ListAIConnections401Response{}, nil
	}

	list, err := h.uc.ListConnections(ctx, userID)
	if err != nil {
		return nil, err
	}

	return api.ListAIConnections200JSONResponse(lo.Map(list, func(c models.AIConnection, _ int) api.AIConnection {
		return toAPIConnection(c)
	})), nil
}

func (h *Handler) SaveAIConnection(ctx context.Context, req api.SaveAIConnectionRequestObject) (api.SaveAIConnectionResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.SaveAIConnection401Response{}, nil
	}

	conn, err := h.uc.SaveConnection(ctx, userID, req.Provider, req.Body.ApiKey, lo.FromPtr(req.Body.Model))
	switch {
	case errors.Is(err, models.ErrValidation):
		return api.SaveAIConnection400Response{}, nil
	case errors.Is(err, models.ErrAIProviderNotFound):
		return api.SaveAIConnection404Response{}, nil
	case errors.Is(err, models.ErrAIKeyInvalid):
		return api.SaveAIConnection422Response{}, nil
	case errors.Is(err, models.ErrAIProviderDown):
		return api.SaveAIConnection502Response{}, nil
	case err != nil:
		return nil, err
	}

	return api.SaveAIConnection200JSONResponse(toAPIConnection(conn)), nil
}

func (h *Handler) DeleteAIConnection(ctx context.Context, req api.DeleteAIConnectionRequestObject) (api.DeleteAIConnectionResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.DeleteAIConnection401Response{}, nil
	}

	err := h.uc.DeleteConnection(ctx, userID, req.Provider)
	if errors.Is(err, models.ErrAIProviderNotFound) || errors.Is(err, models.ErrAIConnectionNotFound) {
		return api.DeleteAIConnection404Response{}, nil
	}
	if err != nil {
		return nil, err
	}

	return api.DeleteAIConnection204Response{}, nil
}

func toAPIConnection(c models.AIConnection) api.AIConnection {
	return api.AIConnection{
		Provider:  c.Provider,
		Model:     c.Model,
		KeyHint:   c.KeyHint,
		CreatedAt: c.CreatedAt,
		UpdatedAt: c.UpdatedAt,
	}
}

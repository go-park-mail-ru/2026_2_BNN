package client

import (
	"context"

	"bnn/internal/models"
	"bnn/internal/pkg/assistant"
	"bnn/internal/pkg/assistant/delivery/grpc/convert"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcerr"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

var _ assistant.Usecase = (*Client)(nil)

type Client struct {
	client gen.AssistantClient
}

func NewClient(conn grpc.ClientConnInterface) *Client {
	return &Client{client: gen.NewAssistantClient(conn)}
}

func (c *Client) ListProviders(ctx context.Context) ([]models.AIProvider, error) {
	resp, err := c.client.ListProviders(ctx, &emptypb.Empty{})
	if err != nil {
		return nil, grpcerr.FromStatus(err)
	}

	return lo.Map(resp.GetProviders(), func(p *gen.Provider, _ int) models.AIProvider { return convert.ProviderFromProto(p) }), nil
}

func (c *Client) ListConnections(ctx context.Context, userID uuid.UUID) ([]models.AIConnection, error) {
	resp, err := c.client.ListConnections(ctx, &gen.ListConnectionsRequest{UserId: userID.String()})
	if err != nil {
		return nil, grpcerr.FromStatus(err)
	}

	return convert.ConnectionsFromProto(resp.GetConnections())
}

func (c *Client) SaveConnection(ctx context.Context, userID uuid.UUID, provider, apiKey, model string) (models.AIConnection, error) {
	resp, err := c.client.SaveConnection(ctx, &gen.SaveConnectionRequest{
		UserId:   userID.String(),
		Provider: provider,
		ApiKey:   apiKey,
		Model:    model,
	})
	if err != nil {
		return models.AIConnection{}, grpcerr.FromStatus(err)
	}

	return convert.ConnectionFromProto(resp)
}

func (c *Client) DeleteConnection(ctx context.Context, userID uuid.UUID, provider string) error {
	_, err := c.client.DeleteConnection(ctx, &gen.DeleteConnectionRequest{UserId: userID.String(), Provider: provider})
	return grpcerr.FromStatus(err)
}

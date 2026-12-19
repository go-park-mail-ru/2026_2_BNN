package client

import (
	"context"

	"bnn/internal/models"
	"bnn/internal/pkg/auth/delivery/grpc/convert"
	"bnn/internal/pkg/auth/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
)

func (c *Client) CreateAPIToken(ctx context.Context, userID uuid.UUID, name string, expiresInDays int) (models.APIToken, string, error) {
	resp, err := c.client.CreateAPIToken(ctx, &gen.CreateAPITokenRequest{
		UserId:        userID.String(),
		Name:          name,
		ExpiresInDays: int32(expiresInDays),
	})
	if err != nil {
		return models.APIToken{}, "", grpcerr.FromStatus(err)
	}

	apiToken, err := convert.APITokenFromProto(resp.GetApiToken())
	if err != nil {
		return models.APIToken{}, "", err
	}

	return apiToken, resp.GetToken(), nil
}

func (c *Client) ListAPITokens(ctx context.Context, userID uuid.UUID) ([]models.APIToken, error) {
	resp, err := c.client.ListAPITokens(ctx, &gen.UserRequest{UserId: userID.String()})
	if err != nil {
		return nil, grpcerr.FromStatus(err)
	}

	tokens := make([]models.APIToken, 0, len(resp.GetApiTokens()))
	for _, t := range resp.GetApiTokens() {
		token, err := convert.APITokenFromProto(t)
		if err != nil {
			return nil, err
		}

		tokens = append(tokens, token)
	}

	return tokens, nil
}

func (c *Client) RevokeAPIToken(ctx context.Context, userID, tokenID uuid.UUID) error {
	_, err := c.client.RevokeAPIToken(ctx, &gen.RevokeAPITokenRequest{UserId: userID.String(), TokenId: tokenID.String()})
	return grpcerr.FromStatus(err)
}

func (c *Client) AuthenticateAPIToken(ctx context.Context, token string) (models.APIToken, error) {
	resp, err := c.client.AuthenticateAPIToken(ctx, &gen.AuthenticateAPITokenRequest{Token: token})
	if err != nil {
		return models.APIToken{}, grpcerr.FromStatus(err)
	}

	return convert.APITokenFromProto(resp)
}

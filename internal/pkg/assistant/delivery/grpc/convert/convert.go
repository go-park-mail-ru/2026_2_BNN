package convert

import (
	"bnn/internal/models"
	"bnn/internal/pkg/assistant/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"

	"google.golang.org/protobuf/types/known/timestamppb"
)

func ProviderToProto(p models.AIProvider) *gen.Provider {
	return &gen.Provider{Id: p.ID, Name: p.Name, KeysUrl: p.KeysURL}
}

func ProviderFromProto(p *gen.Provider) models.AIProvider {
	return models.AIProvider{ID: p.GetId(), Name: p.GetName(), KeysURL: p.GetKeysUrl()}
}

func ConnectionToProto(c models.AIConnection) *gen.Connection {
	return &gen.Connection{
		UserId:    c.UserID.String(),
		Provider:  c.Provider,
		Model:     c.Model,
		KeyHint:   c.KeyHint,
		CreatedAt: timestamppb.New(c.CreatedAt),
		UpdatedAt: timestamppb.New(c.UpdatedAt),
	}
}

func ConnectionFromProto(c *gen.Connection) (models.AIConnection, error) {
	userID, err := grpcconv.ParseUUID(c.GetUserId())
	if err != nil {
		return models.AIConnection{}, err
	}

	return models.AIConnection{
		UserID:    userID,
		Provider:  c.GetProvider(),
		Model:     c.GetModel(),
		KeyHint:   c.GetKeyHint(),
		CreatedAt: c.GetCreatedAt().AsTime(),
		UpdatedAt: c.GetUpdatedAt().AsTime(),
	}, nil
}

func ConnectionsFromProto(list []*gen.Connection) ([]models.AIConnection, error) {
	result := make([]models.AIConnection, 0, len(list))
	for _, c := range list {
		conn, err := ConnectionFromProto(c)
		if err != nil {
			return nil, err
		}
		result = append(result, conn)
	}

	return result, nil
}

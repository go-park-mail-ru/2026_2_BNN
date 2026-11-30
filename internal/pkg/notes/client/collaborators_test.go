package client

import (
	"context"
	"testing"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestGetCollaborators(t *testing.T) {
	ctx := context.Background()
	client, uc := newClient(t)
	userID, noteID := uuid.NewV4(), uuid.NewV4()
	want := []models.Collaborator{
		{UserID: uuid.NewV4(), Login: "anna", Role: "editor"},
		{UserID: uuid.NewV4(), Login: "bob", Avatar: "/avatars/bob.png", Role: "viewer"},
	}

	uc.EXPECT().GetCollaborators(gomock.Any(), userID, noteID).Return(want, nil)
	got, err := client.GetCollaborators(ctx, userID, noteID)
	require.NoError(t, err)
	assert.Equal(t, want, got)

	uc.EXPECT().GetCollaborators(gomock.Any(), userID, noteID).Return(nil, models.ErrForbidden)
	_, err = client.GetCollaborators(ctx, userID, noteID)
	assert.ErrorIs(t, err, models.ErrForbidden)
}

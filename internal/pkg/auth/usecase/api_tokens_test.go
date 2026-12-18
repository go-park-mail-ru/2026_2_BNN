package usecase

import (
	"context"
	"strings"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/auth/mocks"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestCreateAPIToken(t *testing.T) {
	userID := uuid.NewV4()

	tests := []struct {
		name     string
		days     int
		wantDays int
		wantErr  error
	}{
		{name: "default lifetime", days: 0, wantDays: defaultAPITokenDays},
		{name: "own lifetime", days: 30, wantDays: 30},
		{name: "max lifetime", days: maxAPITokenDays, wantDays: maxAPITokenDays},
		{name: "negative", days: -1, wantErr: models.ErrValidation},
		{name: "too long", days: maxAPITokenDays + 1, wantErr: models.ErrValidation},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockRepo(gomock.NewController(t))
			if tt.wantErr == nil {
				repo.EXPECT().CountAPITokens(gomock.Any(), userID).Return(0, nil)
				repo.EXPECT().CreateAPIToken(gomock.Any(), gomock.Any()).Return(nil)
			}

			got, token, err := NewUsecase(repo, nil, nil, secret).CreateAPIToken(context.Background(), userID, "Claude Code", tt.days)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}

			require.NoError(t, err)
			assert.True(t, strings.HasPrefix(token, apiTokenPrefix))
			assert.Equal(t, got.CreatedAt.AddDate(0, 0, tt.wantDays), got.ExpiresAt)
		})
	}
}

func TestAuthenticateAPIToken(t *testing.T) {
	const token = apiTokenPrefix + "secret"
	now := time.Now()
	stored := models.APIToken{ID: uuid.NewV4(), UserID: uuid.NewV4(), ExpiresAt: now.Add(time.Hour)}

	tests := []struct {
		name      string
		token     string
		stored    models.APIToken
		readErr   error
		wantTouch bool
		touchErr  error
		wantErr   error
	}{
		{name: "never used", token: token, stored: stored, wantTouch: true},
		{name: "used long ago", token: token, stored: withLastUsed(stored, now.Add(-time.Hour)), wantTouch: true},
		{name: "used just now", token: token, stored: withLastUsed(stored, now.Add(-time.Minute))},
		{name: "expired", token: token, stored: models.APIToken{ID: stored.ID, ExpiresAt: now.Add(-time.Second)}, wantErr: models.ErrInvalidToken},
		{name: "unknown", token: token, readErr: models.ErrAPITokenNotFound, wantErr: models.ErrInvalidToken},
		{name: "wrong prefix", token: "secret", wantErr: models.ErrInvalidToken},
		{name: "read failed", token: token, readErr: errDB, wantErr: errDB},
		{name: "touch failed", token: token, stored: stored, wantTouch: true, touchErr: errDB, wantErr: errDB},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mocks.NewMockRepo(gomock.NewController(t))
			if strings.HasPrefix(tt.token, apiTokenPrefix) {
				repo.EXPECT().ReadAPIToken(gomock.Any(), hashToken(tt.token)).Return(tt.stored, tt.readErr)
			}
			if tt.wantTouch {
				repo.EXPECT().TouchAPIToken(gomock.Any(), tt.stored.ID).Return(tt.touchErr)
			}

			got, err := NewUsecase(repo, nil, nil, secret).AuthenticateAPIToken(context.Background(), tt.token)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.stored, got)
		})
	}
}

func withLastUsed(token models.APIToken, at time.Time) models.APIToken {
	token.LastUsedAt = lo.ToPtr(at)
	return token
}

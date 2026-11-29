package usecase

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
)

const (
	apiTokenPrefix        = "bnn_"
	maxAPITokenNameLength = 64
	maxAPITokensPerUser   = 10
)

func (u *Usecase) CreateAPIToken(ctx context.Context, userID uuid.UUID, name string) (models.APIToken, string, error) {
	name = strings.TrimSpace(name)
	nameLength := utf8.RuneCountInString(name)
	if nameLength == 0 || nameLength > maxAPITokenNameLength {
		return models.APIToken{}, "", fmt.Errorf("%w: invalid token name length", models.ErrValidation)
	}

	count, err := u.repo.CountAPITokens(ctx, userID)
	if err != nil {
		return models.APIToken{}, "", err
	}
	if count >= maxAPITokensPerUser {
		return models.APIToken{}, "", models.ErrAPITokenLimit
	}

	token := apiTokenPrefix + rand.Text()

	apiToken := models.APIToken{
		ID:        uuid.NewV4(),
		UserID:    userID,
		Name:      name,
		TokenHash: hashToken(token),
		CreatedAt: time.Now().UTC(),
	}

	if err := u.repo.CreateAPIToken(ctx, apiToken); err != nil {
		return models.APIToken{}, "", err
	}

	return apiToken, token, nil
}

func (u *Usecase) ListAPITokens(ctx context.Context, userID uuid.UUID) ([]models.APIToken, error) {
	return u.repo.ReadAPITokens(ctx, userID)
}

func (u *Usecase) RevokeAPIToken(ctx context.Context, userID, tokenID uuid.UUID) error {
	return u.repo.DeleteAPIToken(ctx, userID, tokenID)
}

func (u *Usecase) AuthenticateAPIToken(ctx context.Context, token string) (uuid.UUID, error) {
	if !strings.HasPrefix(token, apiTokenPrefix) {
		return uuid.Nil, models.ErrInvalidToken
	}

	userID, err := u.repo.UseAPIToken(ctx, hashToken(token))
	if errors.Is(err, models.ErrAPITokenNotFound) {
		return uuid.Nil, models.ErrInvalidToken
	}
	if err != nil {
		return uuid.Nil, err
	}

	return userID, nil
}

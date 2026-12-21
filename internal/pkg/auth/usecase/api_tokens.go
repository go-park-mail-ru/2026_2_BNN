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
	defaultAPITokenDays   = 90
	maxAPITokenDays       = 365
	apiTokenTouchInterval = 10 * time.Minute
)

func (u *Usecase) CreateAPIToken(ctx context.Context, userID uuid.UUID, name string, expiresInDays int) (models.APIToken, string, error) {
	name = strings.TrimSpace(name)
	nameLength := utf8.RuneCountInString(name)
	if nameLength == 0 || nameLength > maxAPITokenNameLength {
		return models.APIToken{}, "", fmt.Errorf("%w: invalid token name length", models.ErrValidation)
	}

	if expiresInDays == 0 {
		expiresInDays = defaultAPITokenDays
	}
	if expiresInDays < 1 || expiresInDays > maxAPITokenDays {
		return models.APIToken{}, "", fmt.Errorf("%w: token lifetime must be from 1 to %d days", models.ErrValidation, maxAPITokenDays)
	}

	count, err := u.repo.CountAPITokens(ctx, userID)
	if err != nil {
		return models.APIToken{}, "", err
	}
	if count >= maxAPITokensPerUser {
		return models.APIToken{}, "", models.ErrAPITokenLimit
	}

	token := apiTokenPrefix + rand.Text()
	now := time.Now().UTC()

	apiToken := models.APIToken{
		ID:        uuid.NewV4(),
		UserID:    userID,
		Name:      name,
		TokenHash: hashToken(token),
		CreatedAt: now,
		ExpiresAt: now.AddDate(0, 0, expiresInDays),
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

func (u *Usecase) AuthenticateAPIToken(ctx context.Context, token string) (models.APIToken, error) {
	if !strings.HasPrefix(token, apiTokenPrefix) {
		return models.APIToken{}, models.ErrInvalidToken
	}

	apiToken, err := u.repo.ReadAPIToken(ctx, hashToken(token))
	if errors.Is(err, models.ErrAPITokenNotFound) {
		return models.APIToken{}, models.ErrInvalidToken
	}
	if err != nil {
		return models.APIToken{}, err
	}

	now := time.Now()
	if !now.Before(apiToken.ExpiresAt) {
		return models.APIToken{}, models.ErrInvalidToken
	}

	if apiToken.LastUsedAt == nil || now.Sub(*apiToken.LastUsedAt) >= apiTokenTouchInterval {
		if err := u.repo.TouchAPIToken(ctx, apiToken.ID); err != nil {
			return models.APIToken{}, err
		}
	}

	return apiToken, nil
}

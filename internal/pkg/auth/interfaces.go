package auth

import (
	"context"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
)

//go:generate go run go.uber.org/mock/mockgen -source=interfaces.go -destination=mocks/mocks.go -package=mocks

type Usecase interface {
	SignUp(ctx context.Context, login, password string) (models.User, models.AuthTokens, error)
	SignIn(ctx context.Context, login, password string) (models.User, models.AuthTokens, error)
	Refresh(ctx context.Context, refreshToken string) (models.AuthTokens, error)
	Logout(ctx context.Context, refreshToken string) error
	Authenticate(ctx context.Context, accessToken string) (uuid.UUID, error)
	GetUser(ctx context.Context, userID uuid.UUID) (models.User, error)
	ChangePassword(ctx context.Context, userID uuid.UUID, oldPassword, newPassword string) (models.AuthTokens, error)
	UpdateAvatar(ctx context.Context, userID uuid.UUID, data []byte, contentType string) (models.User, error)
	Generate2FA(ctx context.Context, userID uuid.UUID) ([]byte, error)
	Enable2FA(ctx context.Context, userID uuid.UUID, code string) error
	GetOAuthURL(ctx context.Context, provider, state string) (string, error)
	HandleOAuthCallback(ctx context.Context, provider, code string) (models.User, models.AuthTokens, error)
	Disable2FA(ctx context.Context, userID uuid.UUID, code string) error
	VerifyTwoFactor(ctx context.Context, twoFactorToken, code string) (models.User, models.AuthTokens, error)
	GetUserByLogin(ctx context.Context, login string) (uuid.UUID, error)

	CreateAPIToken(ctx context.Context, userID uuid.UUID, name string, expiresInDays int) (models.APIToken, string, error)
	ListAPITokens(ctx context.Context, userID uuid.UUID) ([]models.APIToken, error)
	RevokeAPIToken(ctx context.Context, userID, tokenID uuid.UUID) error
	AuthenticateAPIToken(ctx context.Context, token string) (models.APIToken, error)
}

type Repo interface {
	CreateUser(ctx context.Context, user models.User) error
	ReadUserByLogin(ctx context.Context, login string) (models.User, error)
	ReadUserByID(ctx context.Context, id uuid.UUID) (models.User, error)
	UpdateAvatar(ctx context.Context, user models.User) error
	UpdatePassword(ctx context.Context, userID uuid.UUID, hash []byte) error

	CreateRefreshToken(ctx context.Context, token models.RefreshToken) error
	RevokeRefreshToken(ctx context.Context, tokenHash []byte) (models.RefreshToken, error)
	ReadRefreshToken(ctx context.Context, tokenHash []byte) (models.RefreshToken, error)
	DeleteRefreshToken(ctx context.Context, tokenHash []byte) (models.RefreshToken, error)
	DeleteUserRefreshTokens(ctx context.Context, userID uuid.UUID) error
	IsSessionActive(ctx context.Context, sessionID uuid.UUID) (bool, error)

	Set2FAStatus(ctx context.Context, userID uuid.UUID, enabled bool) error
	UpdateTOTPSecret(ctx context.Context, userID uuid.UUID, secret string) error

	ReadUserByEmail(ctx context.Context, email string) (models.User, error)

	CreateAPIToken(ctx context.Context, token models.APIToken) error
	CountAPITokens(ctx context.Context, userID uuid.UUID) (int, error)
	ReadAPITokens(ctx context.Context, userID uuid.UUID) ([]models.APIToken, error)
	DeleteAPIToken(ctx context.Context, userID, tokenID uuid.UUID) error
	ReadAPIToken(ctx context.Context, tokenHash []byte) (models.APIToken, error)
	TouchAPIToken(ctx context.Context, tokenID uuid.UUID) error
}

type Storage interface {
	PutFile(ctx context.Context, key string, data []byte, contentType string) error
	DeleteFile(ctx context.Context, key string) error
	PublicPath(key string) (string, error)
}

type OAuthProvider interface {
	AuthURL(state string) string
	ReadProfile(ctx context.Context, code string) (models.OAuthProfile, error)
}

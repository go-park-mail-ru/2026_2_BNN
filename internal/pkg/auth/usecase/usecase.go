package usecase

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"time"
	"unicode/utf8"

	"bnn/internal/models"
	"bnn/internal/pkg/auth"
	"bnn/internal/pkg/utils/ratelimit"

	uuid "github.com/satori/go.uuid"

	"encoding/base32"

	"github.com/dgryski/dgoogauth"
	"github.com/skip2/go-qrcode"
	"golang.org/x/time/rate"
)

const (
	minLoginLength    = 3
	maxLoginLength    = 20
	minPasswordLength = 8
	maxPasswordLength = 128
	issuerName        = "BNN"
	githubProvider    = "github"
	attemptBurst      = 5
	attemptInterval   = 12 * time.Second
	attemptIdleTTL    = 10 * time.Minute
)

type Usecase struct {
	repo     auth.Repo
	storage  auth.Storage
	oauth    auth.OAuthProvider
	secret   []byte
	attempts *ratelimit.Limiter
}

var allowedAvatarTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

var loginPattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

func NewUsecase(repo auth.Repo, storage auth.Storage, oauth auth.OAuthProvider, secret string) *Usecase {
	return &Usecase{
		repo:     repo,
		storage:  storage,
		oauth:    oauth,
		secret:   []byte(secret),
		attempts: ratelimit.New(rate.Every(attemptInterval), attemptBurst, attemptIdleTTL),
	}
}

func (u *Usecase) allowAttempt(userID uuid.UUID) error {
	if u.attempts.Wait(userID) > 0 {
		return models.ErrTooManyAttempts
	}
	return nil
}

func (u *Usecase) SignUp(ctx context.Context, login, password string) (models.User, models.AuthTokens, error) {
	if err := validateCredentials(login, password); err != nil {
		return models.User{}, models.AuthTokens{}, err
	}

	passwordHash, err := hashPassword(password)
	if err != nil {
		return models.User{}, models.AuthTokens{}, err
	}

	now := time.Now().UTC()

	user := models.User{
		ID:           uuid.NewV4(),
		Login:        login,
		PasswordHash: passwordHash,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if err := u.repo.CreateUser(ctx, user); err != nil {
		return models.User{}, models.AuthTokens{}, err
	}

	tokens, err := u.createTokens(ctx, user.ID)
	if err != nil {
		return models.User{}, models.AuthTokens{}, err
	}

	return user, tokens, nil
}

func (u *Usecase) SignIn(ctx context.Context, login, password string) (models.User, models.AuthTokens, error) {
	user, err := u.repo.ReadUserByLogin(ctx, login)
	if errors.Is(err, models.ErrUserNotFound) {
		return models.User{}, models.AuthTokens{}, models.ErrInvalidCredentials
	}
	if err != nil {
		return models.User{}, models.AuthTokens{}, err
	}

	if user.IsExternal {
		return models.User{}, models.AuthTokens{}, models.ErrOAuthAccount
	}

	if err := u.allowAttempt(user.ID); err != nil {
		return models.User{}, models.AuthTokens{}, err
	}

	if !verifyPassword(password, user.PasswordHash) {
		return models.User{}, models.AuthTokens{}, models.ErrInvalidCredentials
	}

	tokens, err := u.startSession(ctx, user)
	if err != nil {
		return models.User{}, models.AuthTokens{}, err
	}

	return user, tokens, nil
}

func (u *Usecase) Refresh(ctx context.Context, refreshToken string) (models.AuthTokens, error) {
	hash := hashToken(refreshToken)

	token, err := u.repo.RevokeRefreshToken(ctx, hash)
	if errors.Is(err, models.ErrRefreshTokenNotFound) {
		return models.AuthTokens{}, u.handleRefreshReuse(ctx, hash)
	}
	if err != nil {
		return models.AuthTokens{}, err
	}

	if time.Now().After(token.ExpiresAt) {
		return models.AuthTokens{}, models.ErrInvalidToken
	}

	return u.createTokens(ctx, token.UserID)
}

func (u *Usecase) handleRefreshReuse(ctx context.Context, hash []byte) error {
	token, err := u.repo.ReadRefreshToken(ctx, hash)
	if errors.Is(err, models.ErrRefreshTokenNotFound) {
		return models.ErrInvalidToken
	}
	if err != nil {
		return err
	}

	if err := u.repo.DeleteUserRefreshTokens(ctx, token.UserID); err != nil {
		return err
	}

	return models.ErrInvalidToken
}

func (u *Usecase) Logout(ctx context.Context, refreshToken string) error {
	_, err := u.repo.DeleteRefreshToken(ctx, hashToken(refreshToken))
	if errors.Is(err, models.ErrRefreshTokenNotFound) {
		return nil
	}

	return err
}

func (u *Usecase) Authenticate(ctx context.Context, accessToken string) (uuid.UUID, error) {
	userID, sessionID, err := u.parseToken(accessToken, accessAudience)
	if err != nil {
		return uuid.Nil, models.ErrInvalidToken
	}

	active, err := u.repo.IsSessionActive(ctx, sessionID)
	if err != nil {
		return uuid.Nil, err
	}
	if !active {
		return uuid.Nil, models.ErrInvalidToken
	}

	return userID, nil
}

func (u *Usecase) GetUser(ctx context.Context, userID uuid.UUID) (models.User, error) {
	return u.repo.ReadUserByID(ctx, userID)
}

func (u *Usecase) ChangePassword(ctx context.Context, userID uuid.UUID, oldPassword, newPassword string) (models.AuthTokens, error) {
	if err := validatePassword(newPassword); err != nil {
		return models.AuthTokens{}, err
	}

	user, err := u.repo.ReadUserByID(ctx, userID)
	if err != nil {
		return models.AuthTokens{}, err
	}

	if user.IsExternal {
		return models.AuthTokens{}, models.ErrOAuthAccount
	}

	if err := u.allowAttempt(userID); err != nil {
		return models.AuthTokens{}, err
	}

	if !verifyPassword(oldPassword, user.PasswordHash) {
		return models.AuthTokens{}, models.ErrWrongPassword
	}

	passwordHash, err := hashPassword(newPassword)
	if err != nil {
		return models.AuthTokens{}, err
	}

	if err := u.repo.UpdatePassword(ctx, userID, passwordHash); err != nil {
		return models.AuthTokens{}, err
	}

	if err := u.repo.DeleteUserRefreshTokens(ctx, userID); err != nil {
		return models.AuthTokens{}, err
	}

	return u.createTokens(ctx, userID)
}

func (u *Usecase) createTokens(ctx context.Context, userID uuid.UUID) (models.AuthTokens, error) {
	now := time.Now().UTC()
	accessExpiresAt := now.Add(accessTokenTTL)
	refreshExpiresAt := now.Add(refreshTokenTTL)

	sessionID := uuid.NewV4()

	accessToken, err := u.newToken(userID, sessionID, accessAudience, accessExpiresAt)
	if err != nil {
		return models.AuthTokens{}, fmt.Errorf("create access token: %w", err)
	}

	refreshToken := rand.Text()

	err = u.repo.CreateRefreshToken(ctx, models.RefreshToken{
		ID:        sessionID,
		TokenHash: hashToken(refreshToken),
		UserID:    userID,
		ExpiresAt: refreshExpiresAt,
		CreatedAt: now,
	})
	if err != nil {
		return models.AuthTokens{}, err
	}

	return models.AuthTokens{
		AccessToken:      accessToken,
		AccessExpiresAt:  accessExpiresAt,
		RefreshToken:     refreshToken,
		RefreshExpiresAt: refreshExpiresAt,
	}, nil
}

func validateCredentials(login, password string) error {
	loginLength := utf8.RuneCountInString(login)
	if loginLength < minLoginLength || loginLength > maxLoginLength {
		return fmt.Errorf("%w: invalid login length", models.ErrValidation)
	}
	if !loginPattern.MatchString(login) {
		return fmt.Errorf("%w: invalid login characters", models.ErrValidation)
	}

	return validatePassword(password)
}

func validatePassword(password string) error {
	passwordLength := utf8.RuneCountInString(password)
	if passwordLength < minPasswordLength || passwordLength > maxPasswordLength {
		return fmt.Errorf("%w: invalid password length", models.ErrValidation)
	}

	return nil
}

func (u *Usecase) UpdateAvatar(ctx context.Context, userID uuid.UUID, data []byte, contentType string) (models.User, error) {
	ext, ok := allowedAvatarTypes[contentType]
	if !ok {
		return models.User{}, models.ErrUnsupportedFileType
	}

	user, err := u.repo.ReadUserByID(ctx, userID)
	if err != nil {
		return models.User{}, err
	}

	key := fmt.Sprintf("%s%s", uuid.NewV4(), ext)
	avatar, err := u.storage.PublicPath(key)
	if err != nil {
		return models.User{}, err
	}
	if err := u.storage.PutFile(ctx, key, data, contentType); err != nil {
		return models.User{}, err
	}

	oldAvatar := user.Avatar
	user.Avatar = avatar
	user.UpdatedAt = time.Now().UTC()
	if err := u.repo.UpdateAvatar(ctx, user); err != nil {
		_ = u.storage.DeleteFile(ctx, key)
		return models.User{}, err
	}

	if oldAvatar != "" {
		_ = u.storage.DeleteFile(ctx, path.Base(oldAvatar))
	}
	return user, nil
}

func (u *Usecase) Generate2FA(ctx context.Context, userID uuid.UUID) ([]byte, error) {
	user, err := u.repo.ReadUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if user.Is2FAEnabled {
		return nil, models.ErrTwoFactorEnabled
	}

	secretBytes := make([]byte, 20)
	if _, err := rand.Read(secretBytes); err != nil {
		return nil, fmt.Errorf("generate secret: %w", err)
	}
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secretBytes)

	if err := u.repo.UpdateTOTPSecret(ctx, userID, secret); err != nil {
		return nil, err
	}

	otpURL := url.URL{
		Scheme:   "otpauth",
		Host:     "totp",
		Path:     fmt.Sprintf("/%s:%s", issuerName, user.Login),
		RawQuery: url.Values{"secret": {secret}, "issuer": {issuerName}}.Encode(),
	}

	png, err := qrcode.Encode(otpURL.String(), qrcode.Medium, 256)
	if err != nil {
		return nil, fmt.Errorf("generate qr: %w", err)
	}

	return png, nil
}

func (u *Usecase) Enable2FA(ctx context.Context, userID uuid.UUID, code string) error {
	user, err := u.repo.ReadUserByID(ctx, userID)
	if err != nil {
		return err
	}

	if user.TOTPSecret == "" {
		return models.ErrValidation
	}

	if err := u.allowAttempt(userID); err != nil {
		return err
	}

	if !checkCode(user.TOTPSecret, code) {
		return models.ErrInvalidCode
	}

	return u.repo.Set2FAStatus(ctx, userID, true)
}

func (u *Usecase) Disable2FA(ctx context.Context, userID uuid.UUID, code string) error {
	user, err := u.repo.ReadUserByID(ctx, userID)
	if err != nil {
		return err
	}

	if err := u.allowAttempt(userID); err != nil {
		return err
	}

	if !user.Is2FAEnabled || !checkCode(user.TOTPSecret, code) {
		return models.ErrInvalidCode
	}

	if err := u.repo.Set2FAStatus(ctx, userID, false); err != nil {
		return err
	}
	return u.repo.UpdateTOTPSecret(ctx, userID, "")
}

func (u *Usecase) VerifyTwoFactor(ctx context.Context, twoFactorToken, code string) (models.User, models.AuthTokens, error) {
	userID, _, err := u.parseToken(twoFactorToken, twoFactorAudience)
	if err != nil {
		return models.User{}, models.AuthTokens{}, models.ErrInvalidToken
	}

	user, err := u.repo.ReadUserByID(ctx, userID)
	if err != nil {
		return models.User{}, models.AuthTokens{}, err
	}

	if err := u.allowAttempt(userID); err != nil {
		return models.User{}, models.AuthTokens{}, err
	}

	if !user.Is2FAEnabled || !checkCode(user.TOTPSecret, code) {
		return models.User{}, models.AuthTokens{}, models.ErrInvalidCode
	}

	tokens, err := u.createTokens(ctx, user.ID)
	if err != nil {
		return models.User{}, models.AuthTokens{}, err
	}

	return user, tokens, nil
}

func (u *Usecase) startSession(ctx context.Context, user models.User) (models.AuthTokens, error) {
	if !user.Is2FAEnabled {
		return u.createTokens(ctx, user.ID)
	}

	expiresAt := time.Now().UTC().Add(twoFactorTokenTTL)
	token, err := u.newToken(user.ID, uuid.Nil, twoFactorAudience, expiresAt)
	if err != nil {
		return models.AuthTokens{}, fmt.Errorf("create 2fa token: %w", err)
	}

	return models.AuthTokens{TwoFactorToken: token, TwoFactorExpiresAt: expiresAt}, nil
}

func checkCode(secret, code string) bool {
	otp := &dgoogauth.OTPConfig{Secret: secret, WindowSize: 3}
	ok, err := otp.Authenticate(code)
	return err == nil && ok
}

func (u *Usecase) GetOAuthURL(_ context.Context, provider, state string) (string, error) {
	if provider != githubProvider {
		return "", models.ErrValidation
	}
	return u.oauth.AuthURL(state), nil
}

func (u *Usecase) HandleOAuthCallback(ctx context.Context, provider, code string) (models.User, models.AuthTokens, error) {
	if provider != githubProvider {
		return models.User{}, models.AuthTokens{}, models.ErrValidation
	}

	profile, err := u.oauth.ReadProfile(ctx, code)
	if err != nil {
		return models.User{}, models.AuthTokens{}, err
	}

	user, err := u.repo.ReadUserByEmail(ctx, profile.Email)
	if errors.Is(err, models.ErrUserNotFound) {
		user, err = u.createOAuthUser(ctx, profile)
	}
	if err != nil {
		return models.User{}, models.AuthTokens{}, err
	}

	tokens, err := u.startSession(ctx, user)
	if err != nil {
		return models.User{}, models.AuthTokens{}, err
	}

	return user, tokens, nil
}

func (u *Usecase) createOAuthUser(ctx context.Context, profile models.OAuthProfile) (models.User, error) {
	now := time.Now().UTC()
	user := models.User{
		ID:         uuid.NewV4(),
		Login:      profile.Email,
		Email:      profile.Email,
		Avatar:     profile.AvatarURL,
		IsExternal: true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	if err := u.repo.CreateUser(ctx, user); err != nil {
		return models.User{}, err
	}

	return user, nil
}

func (u *Usecase) GetUserByLogin(ctx context.Context, login string) (uuid.UUID, error) {
	user, err := u.repo.ReadUserByLogin(ctx, login)
	if err != nil {
		return uuid.Nil, err
	}

	return user.ID, nil
}

package usecase

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/aitools"
	"bnn/internal/pkg/assistant"
	"bnn/internal/pkg/metrics"
	"bnn/internal/pkg/utils/ratelimit"
	"bnn/internal/pkg/utils/secretbox"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
	"golang.org/x/time/rate"
)

const (
	minKeyLength   = 8
	maxKeyLength   = 512
	maxModelLength = 200
	keyHintLength  = 4

	messagesPerMinute = 10
	messageBurst      = 10
	limiterIdleTTL    = 10 * time.Minute
)

type Usecase struct {
	repo    assistant.Repo
	checker assistant.KeyChecker
	box     *secretbox.Box
	model   assistant.ChatModel
	notes   assistant.NoteReader
	tools   []aitools.Tool
	metrics metrics.Assistant
	limiter *ratelimit.Limiter
	now     func() time.Time

	busyMu sync.Mutex
	busy   map[uuid.UUID]struct{}
}

func NewUsecase(
	repo assistant.Repo,
	checker assistant.KeyChecker,
	box *secretbox.Box,
	model assistant.ChatModel,
	notes assistant.NoteReader,
	tools []aitools.Tool,
	metrics metrics.Assistant,
) *Usecase {
	return &Usecase{
		repo:    repo,
		checker: checker,
		box:     box,
		model:   model,
		notes:   notes,
		tools:   tools,
		metrics: metrics,
		limiter: ratelimit.New(rate.Every(time.Minute/messagesPerMinute), messageBurst, limiterIdleTTL),
		now:     time.Now,
		busy:    make(map[uuid.UUID]struct{}),
	}
}

func (u *Usecase) ListProviders(_ context.Context) ([]models.AIProvider, error) {
	return lo.Map(providers, func(p providerConfig, _ int) models.AIProvider { return p.info }), nil
}

func (u *Usecase) ListConnections(ctx context.Context, userID uuid.UUID) ([]models.AIConnection, error) {
	return u.repo.ReadConnections(ctx, userID)
}

func (u *Usecase) SaveConnection(ctx context.Context, userID uuid.UUID, providerID, apiKey, model string) (models.AIConnection, error) {
	provider, ok := findProvider(providerID)
	if !ok {
		return models.AIConnection{}, models.ErrAIProviderNotFound
	}

	apiKey = strings.TrimSpace(apiKey)
	if err := validateKey(apiKey); err != nil {
		return models.AIConnection{}, err
	}

	model = strings.TrimSpace(model)
	if model == "" {
		model = provider.defaultModel
	}
	if len(model) > maxModelLength {
		return models.AIConnection{}, fmt.Errorf("%w: model is too long", models.ErrValidation)
	}

	if err := u.checker.CheckKey(ctx, provider.baseURL, provider.checkPath, apiKey); err != nil {
		return models.AIConnection{}, err
	}

	conn := models.AIConnection{
		UserID:   userID,
		Provider: provider.info.ID,
		Model:    model,
		KeyHint:  apiKey[len(apiKey)-keyHintLength:],
	}

	return u.repo.SaveConnection(ctx, conn, u.box.Seal([]byte(apiKey), keyContext(userID, provider.info.ID)))
}

func (u *Usecase) DeleteConnection(ctx context.Context, userID uuid.UUID, providerID string) error {
	if _, ok := findProvider(providerID); !ok {
		return models.ErrAIProviderNotFound
	}

	return u.repo.DeleteConnection(ctx, userID, providerID)
}

func validateKey(apiKey string) error {
	if len(apiKey) < minKeyLength || len(apiKey) > maxKeyLength {
		return fmt.Errorf("%w: key length must be from %d to %d", models.ErrValidation, minKeyLength, maxKeyLength)
	}
	if strings.ContainsFunc(apiKey, func(r rune) bool { return r < '!' || r > '~' }) {
		return fmt.Errorf("%w: key contains unexpected characters", models.ErrValidation)
	}

	return nil
}

func keyContext(userID uuid.UUID, provider string) []byte {
	return []byte(userID.String() + "/" + provider)
}

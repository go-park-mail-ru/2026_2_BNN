package usecase

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"bnn/internal/models"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

const maxChatTitleLength = 100

func (u *Usecase) ListChats(ctx context.Context, userID uuid.UUID) ([]models.AIChat, error) {
	return u.repo.ReadChats(ctx, userID)
}

func (u *Usecase) CreateChat(ctx context.Context, userID uuid.UUID, providerID, title string) (models.AIChat, error) {
	if _, ok := findProvider(providerID); !ok {
		return models.AIChat{}, fmt.Errorf("%w: unknown provider", models.ErrValidation)
	}

	title, err := cleanTitle(title)
	if err != nil {
		return models.AIChat{}, err
	}

	conns, err := u.repo.ReadConnections(ctx, userID)
	if err != nil {
		return models.AIChat{}, err
	}
	if !lo.ContainsBy(conns, func(c models.AIConnection) bool { return c.Provider == providerID }) {
		return models.AIChat{}, models.ErrAIConnectionNotFound
	}

	return u.repo.CreateChat(ctx, models.AIChat{
		ID:       uuid.NewV4(),
		UserID:   userID,
		Title:    title,
		Provider: providerID,
	})
}

func (u *Usecase) RenameChat(ctx context.Context, userID, chatID uuid.UUID, title string) (models.AIChat, error) {
	title, err := cleanTitle(title)
	if err != nil {
		return models.AIChat{}, err
	}
	if title == "" {
		return models.AIChat{}, fmt.Errorf("%w: title is empty", models.ErrValidation)
	}

	return u.repo.RenameChat(ctx, userID, chatID, title)
}

func (u *Usecase) DeleteChat(ctx context.Context, userID, chatID uuid.UUID) error {
	return u.repo.DeleteChat(ctx, userID, chatID)
}

func (u *Usecase) ListMessages(ctx context.Context, userID, chatID uuid.UUID) ([]models.AIMessage, error) {
	if _, err := u.repo.ReadChat(ctx, userID, chatID); err != nil {
		return nil, err
	}

	return u.repo.ReadMessages(ctx, chatID)
}

func cleanTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if utf8.RuneCountInString(title) > maxChatTitleLength {
		return "", fmt.Errorf("%w: title is too long", models.ErrValidation)
	}

	return title, nil
}

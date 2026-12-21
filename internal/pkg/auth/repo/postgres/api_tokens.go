package postgres

import (
	"context"
	_ "embed"
	"errors"
	"fmt"

	"bnn/internal/models"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

//go:embed queries/create_api_token.sql
var createAPITokenQuery string

//go:embed queries/count_api_tokens.sql
var countAPITokensQuery string

//go:embed queries/read_api_tokens.sql
var readAPITokensQuery string

//go:embed queries/delete_api_token.sql
var deleteAPITokenQuery string

//go:embed queries/read_api_token.sql
var readAPITokenQuery string

//go:embed queries/touch_api_token.sql
var touchAPITokenQuery string

func (r *Repo) CreateAPIToken(ctx context.Context, token models.APIToken) error {
	_, err := r.db.Exec(ctx, createAPITokenQuery,
		token.ID,
		token.UserID,
		token.Name,
		token.TokenHash,
		token.CreatedAt,
		token.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("create api token: %w", err)
	}

	return nil
}

func (r *Repo) CountAPITokens(ctx context.Context, userID uuid.UUID) (int, error) {
	var count int

	if err := r.db.QueryRow(ctx, countAPITokensQuery, userID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count api tokens: %w", err)
	}

	return count, nil
}

func (r *Repo) ReadAPITokens(ctx context.Context, userID uuid.UUID) ([]models.APIToken, error) {
	rows, err := r.db.Query(ctx, readAPITokensQuery, userID)
	if err != nil {
		return nil, fmt.Errorf("read api tokens: %w", err)
	}
	defer rows.Close()

	var tokens []models.APIToken
	for rows.Next() {
		var token models.APIToken
		err := rows.Scan(
			&token.ID,
			&token.UserID,
			&token.Name,
			&token.CreatedAt,
			&token.ExpiresAt,
			&token.LastUsedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("scan api token: %w", err)
		}

		tokens = append(tokens, token)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read api tokens: %w", err)
	}

	return tokens, nil
}

func (r *Repo) DeleteAPIToken(ctx context.Context, userID, tokenID uuid.UUID) error {
	tag, err := r.db.Exec(ctx, deleteAPITokenQuery, tokenID, userID)
	if err != nil {
		return fmt.Errorf("delete api token: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return models.ErrAPITokenNotFound
	}

	return nil
}

func (r *Repo) ReadAPIToken(ctx context.Context, tokenHash []byte) (models.APIToken, error) {
	var token models.APIToken

	err := r.db.QueryRow(ctx, readAPITokenQuery, tokenHash).Scan(
		&token.ID,
		&token.UserID,
		&token.Name,
		&token.CreatedAt,
		&token.ExpiresAt,
		&token.LastUsedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.APIToken{}, models.ErrAPITokenNotFound
	}
	if err != nil {
		return models.APIToken{}, fmt.Errorf("read api token: %w", err)
	}

	return token, nil
}

func (r *Repo) TouchAPIToken(ctx context.Context, tokenID uuid.UUID) error {
	if _, err := r.db.Exec(ctx, touchAPITokenQuery, tokenID); err != nil {
		return fmt.Errorf("touch api token: %w", err)
	}

	return nil
}

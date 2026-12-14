package postgres

import (
	"context"
	"errors"
	"time"

	"bnn/internal/models"

	"github.com/jackc/pgx/v5"
	uuid "github.com/satori/go.uuid"
)

func (r *Repo) ReadShareExpiry(
	ctx context.Context,
	userID, noteID uuid.UUID,
) (*time.Time, error) {
	tx, err := r.ownedNoteTx(ctx, userID, noteID)
	if err != nil {
		return nil, err
	}
	defer rollbackNoteTx(ctx, tx)

	var expires time.Time
	err = tx.QueryRow(ctx, `
		SELECT expires_at
		FROM note_shares
		WHERE note_id = $1 AND revoked_at IS NULL
		  AND expires_at > statement_timestamp()
	`, noteID).Scan(&expires)

	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &expires, nil
}

func (r *Repo) RotateShare(
	ctx context.Context,
	userID, noteID uuid.UUID,
	tokenHash []byte,
) (time.Time, error) {
	tx, err := r.ownedNoteTx(ctx, userID, noteID)
	if err != nil {
		return time.Time{}, err
	}
	defer rollbackNoteTx(ctx, tx)

	var expires time.Time
	err = tx.QueryRow(ctx, `
		INSERT INTO note_shares (note_id, token_hash, created_at, expires_at)
		VALUES ($1, $2, statement_timestamp(),
		        statement_timestamp() + INTERVAL '168 hours')
		ON CONFLICT (note_id) DO UPDATE SET
		    token_hash = EXCLUDED.token_hash,
		    created_at = EXCLUDED.created_at,
		    expires_at = EXCLUDED.expires_at,
		    revoked_at = NULL
		RETURNING expires_at
	`, noteID, tokenHash).Scan(&expires)
	if err != nil {
		return time.Time{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return time.Time{}, err
	}
	return expires, nil
}

func (r *Repo) RevokeShare(ctx context.Context, userID, noteID uuid.UUID) error {
	tx, err := r.ownedNoteTx(ctx, userID, noteID)
	if err != nil {
		return err
	}
	defer rollbackNoteTx(ctx, tx)

	_, err = tx.Exec(ctx, `
		UPDATE note_shares
		SET revoked_at = statement_timestamp()
		WHERE note_id = $1 AND revoked_at IS NULL
	`, noteID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Одинаковое правило выбора файла для списка блоков и скачивания.
const visibleShareAttachment = `
	SELECT candidate.id, candidate.path
	FROM (
	    SELECT a.id, a.path, count(*) OVER () AS matches
	    FROM attachments a
	    WHERE a.block_id = b.id
	      AND b.content->>'type' IN ('image', 'file')
	      AND (COALESCE(b.content->>'attachmentId', '') = ''
	           OR a.id::text = b.content->>'attachmentId')
	) candidate
	WHERE candidate.matches = 1
`

func (r *Repo) ReadSharedNote(ctx context.Context, tokenHash []byte) ([]byte, error) {
	const query = `
		SELECT jsonb_build_object(
		    'title', n.title,
		    'icon', n.icon,
		    'blocks', COALESCE((
		        SELECT jsonb_agg(jsonb_build_object(
		            'type', CASE
		                WHEN b.content->>'type' IN (
		                    'heading', 'subtitle', 'bulleted', 'numbered',
		                    'quote', 'checklist', 'image', 'file', 'subnote', 'table', 'code'
		                ) THEN b.content->>'type'
		                ELSE 'text'
		            END,
		            'text', CASE
		                WHEN b.content->>'type' = 'subnote' THEN ''
		                WHEN b.content->>'type' = 'table'
		                     AND jsonb_typeof(b.content->'rows') = 'array'
		                THEN COALESCE((
		                    SELECT string_agg(
		                        (SELECT string_agg(c.cell, ' | ' ORDER BY c.col)
		                         FROM jsonb_array_elements_text(r.cells)
		                              WITH ORDINALITY AS c(cell, col)),
		                        E'\n' ORDER BY r.pos
		                    )
		                    FROM jsonb_array_elements(b.content->'rows')
		                         WITH ORDINALITY AS r(cells, pos)
		                    WHERE jsonb_typeof(r.cells) = 'array'
		                ), '')
		                WHEN jsonb_typeof(b.content->'text') = 'string'
		                    THEN b.content->>'text'
		                ELSE ''
		            END,
		            'checked', COALESCE(b.content->'checked' = 'true'::jsonb, false),
		            'rows', CASE
		                WHEN b.content->>'type' = 'table'
		                     AND jsonb_typeof(b.content->'rows') = 'array'
		                THEN b.content->'rows'
		            END,
		            'language', CASE
		                WHEN b.content->>'type' = 'code'
		                     AND jsonb_typeof(b.content->'language') = 'string'
		                THEN b.content->>'language'
		            END,
		            'attachment_id', visible.id
		        ) ORDER BY ordered.position)
		        FROM unnest(n.block_ids) WITH ORDINALITY AS ordered(id, position)
		        JOIN blocks b ON b.id = ordered.id AND b.note_id = n.id
		        LEFT JOIN LATERAL (` + visibleShareAttachment + `) visible ON true
		    ), '[]'::jsonb)
		)
		FROM note_shares s
		JOIN notes n ON n.id = s.note_id
		WHERE s.token_hash = $1 AND s.revoked_at IS NULL
		  AND s.expires_at > statement_timestamp()
	`
	var body []byte
	err := r.db.QueryRow(ctx, query, tokenHash).Scan(&body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, models.ErrNoteNotFound
	}
	return body, err
}

func (r *Repo) ReadSharedAttachmentPath(
	ctx context.Context,
	tokenHash []byte,
	attachmentID uuid.UUID,
) (string, error) {
	const query = `
		SELECT visible.path
		FROM attachments requested
		JOIN blocks b ON b.id = requested.block_id
		JOIN notes n ON n.id = b.note_id
		JOIN note_shares s ON s.note_id = n.id
		JOIN LATERAL (` + visibleShareAttachment + `)
		    visible ON visible.id = requested.id
		WHERE requested.id = $2 AND b.id = ANY(n.block_ids)
		  AND s.token_hash = $1 AND s.revoked_at IS NULL
		  AND s.expires_at > statement_timestamp()
	`
	var path string
	err := r.db.QueryRow(ctx, query, tokenHash, attachmentID).Scan(&path)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", models.ErrAttachmentNotFound
	}
	return path, err
}

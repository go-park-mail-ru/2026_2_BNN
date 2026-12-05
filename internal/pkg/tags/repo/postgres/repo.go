package postgres

import (
	"context"
	_ "embed"
	"errors"
	"fmt"

	"bnn/internal/models"

	"bnn/internal/pkg/database"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	uuid "github.com/satori/go.uuid"
)

const tagNameConstraint = "tags_created_by_name_key"

//go:embed queries/read_tags.sql
var readTagsQuery string

//go:embed queries/read_tag.sql
var readTagQuery string

//go:embed queries/create_tag.sql
var createTagQuery string

//go:embed queries/update_tag.sql
var updateTagQuery string

//go:embed queries/delete_tag.sql
var deleteTagQuery string

type Repo struct {
	db database.DB
}

func NewRepo(db database.DB) *Repo {
	return &Repo{db: db}
}

func (r *Repo) ReadTags(ctx context.Context, userID uuid.UUID) ([]models.Tag, error) {
	rows, err := r.db.Query(ctx, readTagsQuery, userID)
	if err != nil {
		return nil, fmt.Errorf("read tags: %w", err)
	}
	defer rows.Close()

	tags := make([]models.Tag, 0)
	for rows.Next() {
		var tag models.Tag
		err := rows.Scan(&tag.ID, &tag.CreatedBy, &tag.Name, &tag.Color, &tag.CreatedAt, &tag.UpdatedAt)
		if err != nil {
			return nil, fmt.Errorf("scan tag: %w", err)
		}
		tags = append(tags, tag)
	}

	return tags, rows.Err()
}

func (r *Repo) ReadTag(ctx context.Context, id uuid.UUID) (models.Tag, error) {
	var tag models.Tag

	err := r.db.QueryRow(ctx, readTagQuery, id).Scan(&tag.ID, &tag.CreatedBy, &tag.Name, &tag.Color, &tag.CreatedAt, &tag.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Tag{}, models.ErrTagNotFound
	}
	if err != nil {
		return models.Tag{}, fmt.Errorf("read tag: %w", err)
	}

	return tag, nil
}

func (r *Repo) CreateTag(ctx context.Context, tag models.Tag) error {
	_, err := r.db.Exec(ctx, createTagQuery, tag.ID, tag.CreatedBy, tag.Name, tag.Color, tag.CreatedAt, tag.UpdatedAt)
	if isNameTaken(err) {
		return models.ErrTagExists
	}
	if err != nil {
		return fmt.Errorf("create tag: %w", err)
	}

	return nil
}

func (r *Repo) UpdateTag(ctx context.Context, tag models.Tag) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	owner, ids, err := lockTagNotes(ctx, tx, tag.ID)
	if err != nil {
		return err
	}
	if owner != tag.CreatedBy {
		return models.ErrTagNotFound
	}
	_, err = tx.Exec(ctx, updateTagQuery, tag.Name, tag.Color, tag.UpdatedAt, tag.ID)
	if isNameTaken(err) {
		return models.ErrTagExists
	}
	if err != nil {
		return fmt.Errorf("update tag: %w", err)
	}

	events, err := database.CaptureNoteEvents(ctx, tx, ids, owner, "note_edited")
	if err != nil {
		return err
	}
	if err := database.RecordNoteEvents(ctx, tx, owner, events); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repo) DeleteTag(ctx context.Context, id uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	owner, ids, err := lockTagNotes(ctx, tx, id)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, deleteTagQuery, id)
	if err != nil {
		return fmt.Errorf("delete tag: %w", err)
	}

	events, err := database.CaptureNoteEvents(ctx, tx, ids, owner, "note_edited")
	if err != nil {
		return err
	}
	if err := database.RecordNoteEvents(ctx, tx, owner, events); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func lockTagNotes(ctx context.Context, tx pgx.Tx, id uuid.UUID) (uuid.UUID, []uuid.UUID, error) {
	var owner uuid.UUID
	err := tx.QueryRow(ctx, "SELECT created_by FROM tags WHERE id=$1 FOR UPDATE", id).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return owner, nil, models.ErrTagNotFound
	}
	if err != nil {
		return owner, nil, err
	}
	rows, err := tx.Query(ctx, "SELECT n.id FROM notes n JOIN note_tags nt ON nt.note_id=n.id WHERE nt.tag_id=$1 ORDER BY n.id FOR UPDATE OF n", id)
	if err != nil {
		return owner, nil, err
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var noteID uuid.UUID
		if err := rows.Scan(&noteID); err != nil {
			return owner, nil, err
		}
		ids = append(ids, noteID)
	}
	return owner, ids, rows.Err()
}

func isNameTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.ConstraintName == tagNameConstraint
}

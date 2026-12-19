package postgres

import (
	"context"
	_ "embed"
	"fmt"

	"bnn/internal/models"
	"bnn/internal/pkg/database"

	uuid "github.com/satori/go.uuid"
)

//go:embed queries/read_connections.sql
var readConnectionsQuery string

//go:embed queries/save_connection.sql
var saveConnectionQuery string

//go:embed queries/delete_connection.sql
var deleteConnectionQuery string

type Repo struct {
	db database.DB
}

func NewRepo(db database.DB) *Repo {
	return &Repo{db: db}
}

func (r *Repo) ReadConnections(ctx context.Context, userID uuid.UUID) ([]models.AIConnection, error) {
	rows, err := r.db.Query(ctx, readConnectionsQuery, userID)
	if err != nil {
		return nil, fmt.Errorf("read ai connections: %w", err)
	}
	defer rows.Close()

	conns := make([]models.AIConnection, 0)
	for rows.Next() {
		var conn models.AIConnection
		err := rows.Scan(&conn.UserID, &conn.Provider, &conn.Model, &conn.KeyHint, &conn.CreatedAt, &conn.UpdatedAt)
		if err != nil {
			return nil, fmt.Errorf("scan ai connection: %w", err)
		}
		conns = append(conns, conn)
	}

	return conns, rows.Err()
}

func (r *Repo) SaveConnection(ctx context.Context, conn models.AIConnection, encryptedKey []byte) (models.AIConnection, error) {
	err := r.db.QueryRow(ctx, saveConnectionQuery, conn.UserID, conn.Provider, encryptedKey, conn.KeyHint, conn.Model).
		Scan(&conn.CreatedAt, &conn.UpdatedAt)
	if err != nil {
		return models.AIConnection{}, fmt.Errorf("save ai connection: %w", err)
	}

	return conn, nil
}

func (r *Repo) DeleteConnection(ctx context.Context, userID uuid.UUID, provider string) error {
	tag, err := r.db.Exec(ctx, deleteConnectionQuery, userID, provider)
	if err != nil {
		return fmt.Errorf("delete ai connection: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return models.ErrAIConnectionNotFound
	}

	return nil
}

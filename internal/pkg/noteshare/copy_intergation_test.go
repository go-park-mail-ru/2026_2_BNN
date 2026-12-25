package noteshare

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"bnn/internal/models"
	notespg "bnn/internal/pkg/notes/repo/postgres"
	"bnn/internal/pkg/noteshare/gen"
	"bnn/internal/testutil"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestCopySharedNotePostgres(t *testing.T) {
	pool := testutil.Postgres(t)
	ctx := context.Background()
	repo := notespg.NewRepo(pool)

	ownerID := uuid.NewV4()
	recipientID := uuid.NewV4()
	collaboratorID := uuid.NewV4()

	for _, id := range []uuid.UUID{
		ownerID,
		recipientID,
		collaboratorID,
	} {
		_, err := pool.Exec(
			ctx,
			`INSERT INTO users (id, login, password_hash)
			 VALUES ($1, $2, $3)`,
			id,
			"user_"+id.String()[:8],
			[]byte("hash"),
		)
		require.NoError(t, err)
	}

	now := time.Now().UTC()

	sourceID := uuid.NewV4()
	attachmentID := uuid.NewV4()
	hiddenAttachmentID := uuid.NewV4()
	sourcePath := uuid.NewV4().String() + ".pdf"
	hiddenPath := uuid.NewV4().String() + ".pdf"

	blocks := []models.Block{
		{
			ID: uuid.NewV4(),
			Content: []byte(`{
				"type": "text",
				"text": "Original content",
				"privateField": "private value"
			}`),
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID: uuid.NewV4(),
			Content: []byte(fmt.Sprintf(`{
				"type": "file",
				"text": "Document",
				"attachmentId": %q
			}`, attachmentID.String())),
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID: uuid.NewV4(),
			Content: []byte(`{
				"type": "subnote",
				"text": "Private child"
			}`),
			CreatedAt: now,
			UpdatedAt: now,
		},
	}

	err := repo.CreateNote(
		ctx,
		models.Note{
			ID:        sourceID,
			CreatedBy: ownerID,
			Title:     "Original note",
			CreatedAt: now,
			UpdatedAt: now,
		},
		blocks,
	)
	require.NoError(t, err)

	_, err = pool.Exec(
		ctx,
		`INSERT INTO attachments (id, block_id, path)
		 VALUES ($1, $2, $3), ($4, $2, $5)`,
		attachmentID,
		blocks[1].ID,
		sourcePath,
		hiddenAttachmentID,
		hiddenPath,
	)
	require.NoError(t, err)

	tagID := uuid.NewV4()

	_, err = pool.Exec(
		ctx,
		`INSERT INTO tags (id, created_by, name, color)
		 VALUES ($1, $2, 'Private tag', '#FFFFFFFF')`,
		tagID,
		ownerID,
	)
	require.NoError(t, err)

	_, err = pool.Exec(
		ctx,
		`INSERT INTO note_tags (note_id, tag_id)
		 VALUES ($1, $2)`,
		sourceID,
		tagID,
	)
	require.NoError(t, err)

	require.NoError(t, repo.AddCollaborator(
		ctx,
		sourceID,
		collaboratorID,
		"viewer",
	))

	pdfData := []byte("%PDF-1.7\n")

	files := &copyStorageStub{
		objects: map[string][]byte{
			sourcePath: pdfData,
			hiddenPath: pdfData,
		},
	}

	server := NewServer(
		repo,
		files,
		nil,
		nil,
		24*time.Hour,
	)

	ownerRequest := &gen.ShareOwnerRequest{
		UserId: ownerID.String(),
		NoteId: sourceID.String(),
	}

	link, err := server.RotateShare(ctx, ownerRequest)
	require.NoError(t, err)
	require.NotEmpty(t, link.GetToken())

	sharedRequest := &gen.SharedNoteRequest{
		Token: link.GetToken(),
	}

	publicNote, err := server.GetSharedNote(ctx, sharedRequest)
	require.NoError(t, err)

	body := string(publicNote.GetJson())

	assert.NotContains(t, body, ownerID.String())
	assert.NotContains(t, body, sourceID.String())
	assert.NotContains(t, body, "private value")
	assert.NotContains(t, body, "Private tag")
	assert.NotContains(t, body, "Private child")
	assert.NotContains(t, body, hiddenAttachmentID.String())
	assert.NotContains(t, body, sourcePath)
	assert.Contains(t, body, attachmentID.String())

	_, err = server.GetSharedAttachment(
		ctx,
		&gen.SharedAttachmentRequest{
			Token:        link.GetToken(),
			AttachmentId: hiddenAttachmentID.String(),
		},
	)
	assert.Equal(t, codes.NotFound, status.Code(err))

	copyRequest := &gen.CopySharedNoteRequest{
		UserId: recipientID.String(),
		Token:  link.GetToken(),
	}

	result, err := server.CopySharedNote(ctx, copyRequest)
	require.NoError(t, err)

	copyID, err := uuid.FromString(result.GetNoteId())
	require.NoError(t, err)

	assert.NotEqual(t, sourceID, copyID)

	copied, err := repo.ReadAccessibleSnapshot(
		ctx,
		recipientID,
		copyID,
	)
	require.NoError(t, err)

	assert.Equal(t, recipientID, copied.CreatedBy)
	assert.Equal(t, "owner", copied.Role)
	assert.Equal(t, "Original note", copied.Title)
	assert.Nil(t, copied.ParentNoteID)
	assert.Empty(t, copied.Tags)

	require.Len(t, copied.Blocks, 2)
	require.Len(t, copied.Attachments, 1)

	assert.NotEqual(t, blocks[0].ID, copied.Blocks[0].ID)
	assert.NotEqual(t, blocks[1].ID, copied.Blocks[1].ID)

	assert.JSONEq(
		t,
		`{"type":"text","text":"Original content"}`,
		string(copied.Blocks[0].Content),
	)

	copiedAttachment := copied.Attachments[0]

	assert.NotEqual(t, attachmentID, copiedAttachment.ID)
	assert.NotEqual(t, sourcePath, copiedAttachment.Path)
	assert.Equal(t, copied.Blocks[1].ID, copiedAttachment.BlockID)

	var fileBlock map[string]any

	require.NoError(t, json.Unmarshal(
		copied.Blocks[1].Content,
		&fileBlock,
	))

	assert.Equal(
		t,
		copiedAttachment.ID.String(),
		fileBlock["attachmentId"],
	)
	assert.Equal(t, "/api/attachments/"+copiedAttachment.ID.String(), fileBlock["url"])
	assert.Equal(t, float64(len(pdfData)), fileBlock["size"])

	assert.Equal(
		t,
		pdfData,
		files.objects[copiedAttachment.Path],
	)

	collaborators, err := repo.ReadCollaborators(ctx, copyID)
	require.NoError(t, err)
	assert.Empty(t, collaborators)

	expiry, err := repo.ReadShareExpiry(
		ctx,
		recipientID,
		copyID,
	)
	require.NoError(t, err)
	assert.Nil(t, expiry)

	library, err := repo.ReadNotes(ctx, recipientID, 100, 0)
	require.NoError(t, err)
	require.Len(t, library, 1)
	assert.Equal(t, copyID, library[0].ID)

	hash, err := shareTokenHash(link.GetToken())
	require.NoError(t, err)

	snapshot, err := repo.ReadSharedNoteSnapshot(ctx, hash)
	require.NoError(t, err)

	t.Run("rollback on attachment insert failure", func(t *testing.T) {
		failedCopy, attachments, err := prepareSharedNoteCopy(
			snapshot.Body,
			recipientID,
		)
		require.NoError(t, err)
		require.Len(t, attachments, 1)

		attachment := attachments[0].target
		attachment.Path = sourcePath

		failedCopy.Attachments = []models.Attachment{
			attachment,
		}

		err = repo.CreateSharedNoteCopy(
			ctx,
			hash,
			snapshot,
			failedCopy,
		)
		require.Error(t, err)

		_, err = repo.ReadNote(ctx, failedCopy.ID)
		require.ErrorIs(t, err, models.ErrNoteNotFound)

		var count int

		err = pool.QueryRow(
			ctx,
			`SELECT count(*) FROM blocks WHERE note_id = $1`,
			failedCopy.ID,
		).Scan(&count)
		require.NoError(t, err)
		assert.Zero(t, count)

		err = pool.QueryRow(
			ctx,
			`SELECT count(*) FROM attachments WHERE id = $1`,
			attachment.ID,
		).Scan(&count)
		require.NoError(t, err)
		assert.Zero(t, count)
	})

	t.Run("stale source version", func(t *testing.T) {
		_, err := pool.Exec(
			ctx,
			`UPDATE notes SET title = 'Changed'
			 WHERE id = $1`,
			sourceID,
		)
		require.NoError(t, err)

		candidate := models.Note{
			ID:        uuid.NewV4(),
			CreatedBy: recipientID,
			Title:     "Stale copy",
		}

		err = repo.CreateSharedNoteCopy(
			ctx,
			hash,
			snapshot,
			candidate,
		)
		require.ErrorIs(t, err, models.ErrNoteConflict)

		_, err = repo.ReadNote(ctx, candidate.ID)
		require.ErrorIs(t, err, models.ErrNoteNotFound)
	})

	t.Run("repeated copy creates another note", func(t *testing.T) {
		second, err := server.CopySharedNote(ctx, copyRequest)
		require.NoError(t, err)

		assert.NotEqual(t, copyID.String(), second.GetNoteId())
		assert.NotEqual(t, sourceID.String(), second.GetNoteId())
	})

	t.Run("revoked share", func(t *testing.T) {
		_, err := server.RevokeShare(ctx, ownerRequest)
		require.NoError(t, err)

		_, err = server.GetSharedNote(ctx, sharedRequest)
		assert.Equal(t, codes.NotFound, status.Code(err))

		_, err = server.CopySharedNote(ctx, copyRequest)
		assert.Equal(t, codes.NotFound, status.Code(err))
	})

	t.Run("expired share", func(t *testing.T) {
		newLink, err := server.RotateShare(ctx, ownerRequest)
		require.NoError(t, err)

		_, err = pool.Exec(
			ctx,
			`UPDATE note_shares
			 SET created_at = clock_timestamp() - interval '8 days',
			     expires_at = clock_timestamp() - interval '1 second'
			 WHERE note_id = $1`,
			sourceID,
		)
		require.NoError(t, err)

		_, err = server.GetSharedNote(
			ctx,
			&gen.SharedNoteRequest{
				Token: newLink.GetToken(),
			},
		)
		assert.Equal(t, codes.NotFound, status.Code(err))

		_, err = server.CopySharedNote(
			ctx,
			&gen.CopySharedNoteRequest{
				UserId: recipientID.String(),
				Token:  newLink.GetToken(),
			},
		)
		assert.Equal(t, codes.NotFound, status.Code(err))
	})

	t.Run("copy survives source deletion", func(t *testing.T) {
		require.NoError(t, repo.DeleteNote(
			ctx,
			sourceID,
			ownerID,
		))

		savedCopy, err := repo.ReadAccessibleSnapshot(
			ctx,
			recipientID,
			copyID,
		)
		require.NoError(t, err)

		assert.Equal(t, "Original note", savedCopy.Title)
		assert.Equal(t, recipientID, savedCopy.CreatedBy)
		require.Len(t, savedCopy.Blocks, 2)
		require.Len(t, savedCopy.Attachments, 1)

		assert.Equal(
			t,
			pdfData,
			files.objects[savedCopy.Attachments[0].Path],
		)
	})
}

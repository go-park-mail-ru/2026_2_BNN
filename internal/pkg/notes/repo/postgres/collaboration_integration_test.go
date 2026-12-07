package postgres_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/repo/postgres"
	"bnn/internal/testutil"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func collaborationPool(t *testing.T) *pgxpool.Pool { return testutil.Postgres(t) }

func seedCollaboration(t *testing.T, pool *pgxpool.Pool) (uuid.UUID, uuid.UUID) {
	t.Helper()
	owner, id := uuid.NewV4(), uuid.NewV4()
	_, err := pool.Exec(context.Background(), "INSERT INTO users(id,login,password_hash) VALUES($1,$2,$3)", owner, "u"+owner.String()[:8], []byte("hash"))
	require.NoError(t, err)
	now := time.Now().UTC()
	require.NoError(t, postgres.NewRepo(pool).CreateNote(context.Background(), models.Note{ID: id, CreatedBy: owner, Title: "original", CreatedAt: now, UpdatedAt: now}, nil))
	return owner, id
}

func TestConcurrentSavesNeverOverwrite(t *testing.T) {
	pool := collaborationPool(t)
	owner, id := seedCollaboration(t, pool)
	repo := postgres.NewRepo(pool)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	initial, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, title := range []string{"first", "second"} {
		go func(title string) {
			<-start
			note := initial
			note.Title = title
			block := models.Block{ID: uuid.NewV4(), Content: []byte(`{"text":"` + title + `"}`), CreatedAt: time.Now(), UpdatedAt: time.Now()}
			results <- repo.UpdateNote(ctx, note, []models.Block{block}, nil, nil, initial.Version, owner)
		}(title)
	}
	close(start)
	var successes, conflicts int
	for range 2 {
		err := <-results
		if err == nil {
			successes++
		} else if errors.Is(err, models.ErrNoteConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	require.Equal(t, 1, successes)
	require.Equal(t, 1, conflicts)
	snapshot, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	require.Greater(t, snapshot.Version, initial.Version)
	require.Len(t, snapshot.Blocks, 1)
	assert.JSONEq(t, `{"text":"`+snapshot.Title+`"}`, string(snapshot.Blocks[0].Content))
	var count int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM blocks WHERE note_id=$1", id).Scan(&count))
	assert.Equal(t, 1, count)
}

func TestCommittedChangesAndRelatedResources(t *testing.T) {
	pool := collaborationPool(t)
	owner, id := seedCollaboration(t, pool)
	repo := postgres.NewRepo(pool)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	listener, err := pgx.ConnectConfig(ctx, pool.Config().ConnConfig.Copy())
	require.NoError(t, err)
	defer listener.Close(context.Background())
	_, err = listener.Exec(ctx, "LISTEN bnn_note_changes")
	require.NoError(t, err)
	initial, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, "UPDATE notes SET title='rolled back' WHERE id=$1", id)
	require.NoError(t, err)
	require.NoError(t, tx.Rollback(ctx))
	quiet, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	_, err = listener.WaitForNotification(quiet)
	stop()
	require.ErrorIs(t, err, context.DeadlineExceeded)
	current, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, initial.Version, current.Version)
	blockID, tagID, attachmentID := uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	_, err = pool.Exec(ctx, "INSERT INTO blocks(id,note_id,content) VALUES($1,$2,'{\"type\":\"checklist\",\"text\":\"before\",\"checked\":false}')", blockID, id)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "UPDATE notes SET block_ids=ARRAY[$1::uuid] WHERE id=$2", blockID, id)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "INSERT INTO tags(id,created_by,name,color) VALUES($1,$2,'tag','#12345678')", tagID, owner)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "INSERT INTO note_tags(note_id,tag_id) VALUES($1,$2)", id, tagID)
	require.NoError(t, err)
	before, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "UPDATE tags SET name='renamed' WHERE id=$1", tagID)
	require.NoError(t, err)
	after, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	assert.Greater(t, after.Version, before.Version)
	assert.Equal(t, "renamed", after.Tags[0].Name)
	_, err = pool.Exec(ctx, "INSERT INTO attachments(id,block_id,path) VALUES($1,$2,'file.png')", attachmentID, blockID)
	require.NoError(t, err)
	withFile, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	assert.Greater(t, withFile.Version, after.Version)
	require.Len(t, withFile.Attachments, 1)
	_, err = pool.Exec(ctx, "DELETE FROM attachments WHERE id=$1", attachmentID)
	require.NoError(t, err)
	withoutFile, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	assert.Greater(t, withoutFile.Version, withFile.Version)
	assert.Empty(t, withoutFile.Attachments)
	_, err = pool.Exec(ctx, "UPDATE blocks SET content=jsonb_set(content,'{text}','\"after\"') WHERE id=$1", blockID)
	require.NoError(t, err)
	stale := models.Block{ID: blockID, Content: []byte(`{"type":"checklist","text":"before","checked":true}`), UpdatedAt: time.Now()}
	require.NoError(t, repo.UpdateBlock(ctx, id, stale, owner))
	final, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"checklist","text":"after","checked":true}`, string(final.Blocks[0].Content))
	event, err := listener.WaitForNotification(ctx)
	require.NoError(t, err)
	assert.Equal(t, id.String(), event.Payload)
}

type pausedSnapshot struct {
	armed            atomic.Bool
	reached, proceed chan struct{}
}

func TestRevocationWinsBeforeBlockedWrite(t *testing.T) {
	pool := collaborationPool(t)
	owner, id := seedCollaboration(t, pool)
	repo := postgres.NewRepo(pool)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	editor := uuid.NewV4()
	_, err := pool.Exec(ctx, "INSERT INTO users(id,login,password_hash) VALUES($1,'editor',$2)", editor, []byte("hash"))
	require.NoError(t, err)
	require.NoError(t, repo.AddCollaborator(ctx, id, editor, "editor"))
	note, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback(context.Background()) }()
	_, err = tx.Exec(ctx, "SELECT id FROM notes WHERE id=$1 FOR UPDATE", id)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, "DELETE FROM note_collaborators WHERE note_id=$1 AND user_id=$2", id, editor)
	require.NoError(t, err)
	result := make(chan error, 1)
	go func() {
		next := note
		next.Title = "unauthorized"
		result <- repo.UpdateNote(ctx, next, nil, nil, nil, note.Version, editor)
	}()
	require.NoError(t, tx.Commit(ctx))
	require.ErrorIs(t, <-result, models.ErrNoteNotFound)
	current, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "original", current.Title)
	assert.Equal(t, owner, current.CreatedBy)
}

func (p *pausedSnapshot) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "CROSS JOIN unnest") && p.armed.CompareAndSwap(true, false) {
		close(p.reached)
		select {
		case <-p.proceed:
		case <-ctx.Done():
		}
	}
	return ctx
}
func (p *pausedSnapshot) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestSnapshotNeverMixesConcurrentVersions(t *testing.T) {
	pool := collaborationPool(t)
	owner, id := seedCollaboration(t, pool)
	repo := postgres.NewRepo(pool)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	blockID := uuid.NewV4()
	_, err := pool.Exec(ctx, "INSERT INTO blocks(id,note_id,content) VALUES($1,$2,'{\"text\":\"old\"}')", blockID, id)
	require.NoError(t, err)
	_, err = pool.Exec(ctx, "UPDATE notes SET block_ids=ARRAY[$1::uuid] WHERE id=$2", blockID, id)
	require.NoError(t, err)
	initial, err := repo.ReadSnapshot(ctx, id)
	require.NoError(t, err)
	tracer := &pausedSnapshot{reached: make(chan struct{}), proceed: make(chan struct{})}
	tracer.armed.Store(true)
	config := pool.Config()
	config.ConnConfig.Tracer = tracer
	reader, err := pgxpool.NewWithConfig(ctx, config)
	require.NoError(t, err)
	defer reader.Close()
	result := make(chan models.Note, 1)
	readError := make(chan error, 1)
	go func() { note, err := postgres.NewRepo(reader).ReadSnapshot(ctx, id); result <- note; readError <- err }()
	select {
	case <-tracer.reached:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	next := initial
	next.Title = "new"
	require.NoError(t, repo.UpdateNote(ctx, next, []models.Block{{ID: blockID, Content: []byte(`{"text":"new"}`), CreatedAt: time.Now(), UpdatedAt: time.Now()}}, nil, nil, initial.Version, owner))
	close(tracer.proceed)
	snapshot := <-result
	require.NoError(t, <-readError)
	assert.Equal(t, initial.Version, snapshot.Version)
	assert.Equal(t, "original", snapshot.Title)
	assert.JSONEq(t, `{"text":"old"}`, string(snapshot.Blocks[0].Content))
}
func TestFavoritesRespectCurrentAccess(t *testing.T) {
	for _, role := range []string{"viewer", "editor"} {
		t.Run(role, func(t *testing.T) {
			pool := collaborationPool(t)
			_, sharedNoteID := seedCollaboration(t, pool)
			userID, ownNoteID := seedCollaboration(t, pool)
			repo := postgres.NewRepo(pool)

			ctx, cancel := context.WithTimeout(
				context.Background(),
				10*time.Second,
			)
			defer cancel()

			require.NoError(t, repo.AddFavorite(ctx, userID, ownNoteID))
			require.NoError(t, repo.AddCollaborator(
				ctx, sharedNoteID, userID, role,
			))
			require.NoError(t, repo.AddFavorite(
				ctx, userID, sharedNoteID,
			))

			checkFavorites := func(expected ...uuid.UUID) {
				t.Helper()

				items, err := repo.ReadFavorites(ctx, userID)
				require.NoError(t, err)

				actual := make([]uuid.UUID, 0, len(items))
				for _, item := range items {
					actual = append(actual, item.ID)
				}

				assert.ElementsMatch(t, expected, actual)
			}

			checkFavorites(ownNoteID, sharedNoteID)

			require.NoError(t, repo.RemoveCollaborator(
				ctx, sharedNoteID, userID,
			))

			checkFavorites(ownNoteID)

			require.NoError(t, repo.AddCollaborator(
				ctx, sharedNoteID, userID, role,
			))
			checkFavorites(ownNoteID, sharedNoteID)
		})
	}
}

func TestCollaboratorRemovalDeniesCurrentInvite(t *testing.T) {
	pool := collaborationPool(t)
	ownerID, noteID := seedCollaboration(t, pool)
	memberID, _ := seedCollaboration(t, pool)
	editorID, _ := seedCollaboration(t, pool)
	repo := postgres.NewRepo(pool)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	require.NoError(t, repo.AddCollaborator(
		ctx, noteID, memberID, "viewer",
	))
	require.NoError(t, repo.AddCollaborator(
		ctx, noteID, editorID, "editor",
	))

	oldInviteID := uuid.NewV4()
	currentInviteID := uuid.NewV4()

	_, err := pool.Exec(ctx, `
		INSERT INTO note_invites (
			id, note_id, expires_at, revoked_at
		)
		VALUES
			(
				$1, $3,
				clock_timestamp() + interval '7 days',
				clock_timestamp()
			),
			(
				$2, $3,
				clock_timestamp() + interval '7 days',
				NULL
			)
	`, oldInviteID, currentInviteID, noteID)
	require.NoError(t, err)

	require.NoError(t, repo.RemoveCollaborator(
		ctx, noteID, memberID,
	))

	_, err = repo.ReadCollaboratorRole(ctx, noteID, memberID)
	require.ErrorIs(t, err, models.ErrNoteNotFound)

	checkDenied := func(inviteID, userID uuid.UUID, expected bool) {
		t.Helper()

		var denied bool
		err := pool.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1
				FROM note_invite_denials
				WHERE invite_id = $1 AND user_id = $2
			)
		`, inviteID, userID).Scan(&denied)

		require.NoError(t, err)
		assert.Equal(t, expected, denied)
	}

	checkDenied(currentInviteID, memberID, true)
	checkDenied(oldInviteID, memberID, false)
	checkDenied(currentInviteID, ownerID, false)
	checkDenied(currentInviteID, editorID, false)

	_, err = pool.Exec(ctx, `
		UPDATE note_invites
		SET revoked_at = clock_timestamp()
		WHERE id = $1
	`, currentInviteID)
	require.NoError(t, err)

	newInviteID := uuid.NewV4()
	_, err = pool.Exec(ctx, `
		INSERT INTO note_invites (id, note_id, expires_at)
		VALUES ($1, $2, clock_timestamp() + interval '7 days')
	`, newInviteID, noteID)
	require.NoError(t, err)

	checkDenied(newInviteID, memberID, false)
	checkDenied(currentInviteID, memberID, true)

	role, err := repo.ReadCollaboratorRole(ctx, noteID, editorID)
	require.NoError(t, err)
	assert.Equal(t, "editor", role)

	require.NoError(t, repo.AddCollaborator(
		ctx, noteID, memberID, "editor",
	))

	role, err = repo.ReadCollaboratorRole(ctx, noteID, memberID)
	require.NoError(t, err)
	assert.Equal(t, "editor", role)
}

func TestCollaboratorsListAndFavoritesAfterRevoke(t *testing.T) {
	pool := collaborationPool(t)
	_, id := seedCollaboration(t, pool)
	repo := postgres.NewRepo(pool)
	ctx := context.Background()
	anna, bob := uuid.NewV4(), uuid.NewV4()
	for _, user := range []uuid.UUID{anna, bob} {
		_, err := pool.Exec(ctx, "INSERT INTO users(id,login,password_hash) VALUES($1,$2,$3)", user, "u"+user.String()[:8], []byte("hash"))
		require.NoError(t, err)
	}
	require.NoError(t, repo.AddCollaborator(ctx, id, anna, "viewer"))
	require.NoError(t, repo.AddCollaborator(ctx, id, bob, "editor"))
	require.NoError(t, repo.AddCollaborator(ctx, id, anna, "editor"))

	list, err := repo.ReadCollaborators(ctx, id)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, anna, list[0].UserID)
	assert.Equal(t, "editor", list[0].Role)
	assert.Equal(t, bob, list[1].UserID)

	require.NoError(t, repo.AddFavorite(ctx, anna, id))
	favorites, err := repo.ReadFavorites(ctx, anna)
	require.NoError(t, err)
	require.Len(t, favorites, 1)

	require.NoError(t, repo.RemoveCollaborator(ctx, id, anna))
	favorites, err = repo.ReadFavorites(ctx, anna)
	require.NoError(t, err)
	assert.Empty(t, favorites)
}

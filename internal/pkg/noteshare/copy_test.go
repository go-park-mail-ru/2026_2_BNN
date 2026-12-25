package noteshare

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"path"
	"testing"
	"time"

	"bnn/internal/models"
	notespg "bnn/internal/pkg/notes/repo/postgres"
	"bnn/internal/pkg/noteshare/gen"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type copyRepoStub struct {
	shareRepo

	snapshot    notespg.SharedNoteSnapshot
	paths       map[uuid.UUID]string
	createErr   error
	createCalls int
	createdNote models.Note
}

func (r *copyRepoStub) ReadSharedNoteSnapshot(
	_ context.Context,
	_ []byte,
) (notespg.SharedNoteSnapshot, error) {
	return r.snapshot, nil
}

func (r *copyRepoStub) ReadSharedAttachmentPath(
	_ context.Context,
	_ []byte,
	attachmentID uuid.UUID,
) (string, error) {
	key, ok := r.paths[attachmentID]
	if !ok {
		return "", models.ErrAttachmentNotFound
	}

	return key, nil
}

func (r *copyRepoStub) CreateSharedNoteCopy(
	_ context.Context,
	_ []byte,
	_ notespg.SharedNoteSnapshot,
	note models.Note,
) error {
	r.createCalls++
	r.createdNote = note

	return r.createErr
}

type copyStorageStub struct {
	prefix  string
	objects map[string][]byte
	putErr  error
	puts    []string
	deletes []string
}

func (s *copyStorageStub) PutFile(
	_ context.Context,
	key string,
	data []byte,
	_ string,
) error {
	s.puts = append(s.puts, key)
	s.objects[key] = append([]byte(nil), data...)

	return s.putErr
}

func (s *copyStorageStub) GetFile(
	_ context.Context,
	key string,
) (models.File, error) {
	data, ok := s.objects[key]
	if !ok {
		return models.File{}, models.ErrAttachmentNotFound
	}

	return models.File{
		Body: io.NopCloser(bytes.NewReader(data)),
		Size: int64(len(data)),
	}, nil
}

func (s *copyStorageStub) DeleteFile(
	_ context.Context,
	key string,
) error {
	s.deletes = append(s.deletes, key)
	delete(s.objects, key)

	return nil
}

func (s *copyStorageStub) PublicPath(key string) (string, error) {
	return "/" + s.prefix + "/" + key, nil
}

func TestCopySharedNoteWorkflow(t *testing.T) {
	tests := []struct {
		name        string
		createErr   error
		putErr      error
		hideFile    bool
		code        codes.Code
		createCalls int
		keepFiles   bool
	}{
		{
			name:        "success",
			code:        codes.OK,
			createCalls: 1,
			keepFiles:   true,
		},
		{
			name:        "source changed",
			createErr:   models.ErrNoteConflict,
			code:        codes.Aborted,
			createCalls: 1,
		},
		{
			name:        "database failure",
			createErr:   errors.New("database unavailable"),
			code:        codes.Internal,
			createCalls: 1,
		},
		{
			name:        "unknown commit result",
			createErr:   notespg.ErrSharedCopyCommitUncertain,
			code:        codes.Internal,
			createCalls: 1,
			keepFiles:   true,
		},
		{
			name:   "upload failure",
			putErr: errors.New("storage unavailable"),
			code:   codes.Internal,
		},
		{
			name:     "attachment no longer available",
			hideFile: true,
			code:     codes.NotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()

			userID := uuid.NewV4()
			sourceNoteID := uuid.NewV4()
			sourceAttachmentID := uuid.NewV4()

			headerKey := uuid.NewV4().String() + ".png"
			iconKey := uuid.NewV4().String() + ".png"
			fileKey := uuid.NewV4().String() + ".pdf"

			pngData := []byte("\x89PNG\r\n\x1a\n")
			pdfData := []byte("%PDF-1.7\n")

			headers := &copyStorageStub{
				prefix: "headers",
				objects: map[string][]byte{
					headerKey: pngData,
				},
			}

			icons := &copyStorageStub{
				prefix: "icons",
				objects: map[string][]byte{
					iconKey: pngData,
				},
			}

			files := &copyStorageStub{
				objects: map[string][]byte{
					fileKey: pdfData,
				},
				putErr: tt.putErr,
			}

			repo := &copyRepoStub{
				snapshot: notespg.SharedNoteSnapshot{
					NoteID:  sourceNoteID,
					Version: 1,
					Body: []byte(fmt.Sprintf(`{
						"title": "Original note",
						"cover": {
							"kind": "image",
							"url": "/headers/%s"
						},
						"note_icon": {
							"kind": "image",
							"url": "/icons/%s"
						},
						"blocks": [{
							"type": "file",
							"text": "Document",
							"attachment_id": "%s"
						}]
					}`,
						headerKey,
						iconKey,
						sourceAttachmentID.String(),
					)),
				},
				paths: map[uuid.UUID]string{
					sourceAttachmentID: fileKey,
				},
				createErr: tt.createErr,
			}

			if tt.hideFile {
				delete(repo.paths, sourceAttachmentID)
			}

			server := NewServer(
				repo,
				files,
				headers,
				icons,
				24*time.Hour,
			)

			token := base64.RawURLEncoding.EncodeToString(
				bytes.Repeat([]byte{1}, tokenBytes),
			)

			response, err := server.CopySharedNote(
				ctx,
				&gen.CopySharedNoteRequest{
					UserId: userID.String(),
					Token:  token,
				},
			)

			assert.Equal(t, tt.code, status.Code(err))
			assert.Equal(t, tt.createCalls, repo.createCalls)

			if tt.code == codes.OK {
				require.NoError(t, err)
				require.NotNil(t, response)

				note := repo.createdNote

				assert.Equal(t, note.ID.String(), response.GetNoteId())
				assert.Equal(t, userID, note.CreatedBy)
				assert.NotEqual(t, sourceNoteID, note.ID)
				assert.Nil(t, note.ParentNoteID)

				assert.NotEqual(
					t,
					"/headers/"+headerKey,
					note.Header,
				)

				assert.NotEqual(
					t,
					"/icons/"+iconKey,
					note.IconImage,
				)

				require.Len(t, note.Blocks, 1)
				require.Len(t, note.Attachments, 1)

				attachment := note.Attachments[0]

				assert.NotEqual(
					t,
					sourceAttachmentID,
					attachment.ID,
				)

				assert.Equal(
					t,
					note.Blocks[0].ID,
					attachment.BlockID,
				)

				assert.NotEqual(t, fileKey, attachment.Path)
				assert.Equal(t, pdfData, files.objects[attachment.Path])

				assert.Equal(
					t,
					pngData,
					headers.objects[path.Base(note.Header)],
				)

				assert.Equal(
					t,
					pngData,
					icons.objects[path.Base(note.IconImage)],
				)
			} else {
				require.Error(t, err)
				assert.Nil(t, response)
			}

			for _, storage := range []*copyStorageStub{
				headers,
				icons,
				files,
			} {
				if tt.keepFiles {
					require.Len(t, storage.puts, 1)
					assert.Empty(t, storage.deletes)
					assert.Len(t, storage.objects, 2)
				} else {
					assert.ElementsMatch(
						t,
						storage.puts,
						storage.deletes,
					)
					assert.Len(t, storage.objects, 1)
				}
			}

			assert.Equal(t, pngData, headers.objects[headerKey])
			assert.Equal(t, pngData, icons.objects[iconKey])
			assert.Equal(t, pdfData, files.objects[fileKey])
		})
	}
}

func TestCopySharedNoteAttachmentMetadata(t *testing.T) {
	fileID := uuid.NewV4()
	imageID := uuid.NewV4()
	fileKey := fileID.String() + ".pdf"
	imageKey := imageID.String() + ".png"
	pdfData := []byte("%PDF-1.7\n")
	pngData := []byte("\x89PNG\r\n\x1a\n")

	repo := &copyRepoStub{
		snapshot: notespg.SharedNoteSnapshot{
			NoteID:  uuid.NewV4(),
			Version: 1,
			Body: []byte(fmt.Sprintf(`{
				"blocks": [
					{"type":"file","text":"Document","attachment_id":%q,"url":%q,"size":1},
					{"type":"subnote"},
					{"type":"text","text":"Between attachments"},
					{"type":"image","text":"Picture","attachment_id":%q,"url":%q,"size":1}
				]
			}`,
				fileID.String(),
				"/api/attachments/"+fileID.String(),
				imageID.String(),
				"/api/attachments/"+imageID.String(),
			)),
		},
		paths: map[uuid.UUID]string{
			fileID:  fileKey,
			imageID: imageKey,
		},
	}
	files := &copyStorageStub{
		objects: map[string][]byte{
			fileKey:  pdfData,
			imageKey: pngData,
		},
	}

	server := NewServer(repo, files, nil, nil, 24*time.Hour)
	_, err := server.CopySharedNote(context.Background(), &gen.CopySharedNoteRequest{
		UserId: uuid.NewV4().String(),
		Token:  base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{1}, tokenBytes)),
	})
	require.NoError(t, err)
	require.Equal(t, 1, repo.createCalls)

	note := repo.createdNote
	require.Len(t, note.Blocks, 3)
	require.Len(t, note.Attachments, 2)
	assert.JSONEq(t, `{"type":"text","text":"Between attachments"}`, string(note.Blocks[1].Content))

	for i, test := range []struct {
		blockIndex int
		kind       string
		text       string
		sourceID   uuid.UUID
		data       []byte
	}{
		{0, "file", "Document", fileID, pdfData},
		{2, "image", "Picture", imageID, pngData},
	} {
		attachment := note.Attachments[i]
		block := note.Blocks[test.blockIndex]
		assert.NotEqual(t, test.sourceID, attachment.ID)
		assert.Equal(t, block.ID, attachment.BlockID)
		assert.Equal(t, test.data, files.objects[attachment.Path])
		assert.JSONEq(t, fmt.Sprintf(
			`{"type":%q,"text":%q,"attachmentId":%q,"url":%q,"size":%d}`,
			test.kind,
			test.text,
			attachment.ID.String(),
			"/api/attachments/"+attachment.ID.String(),
			len(test.data),
		), string(block.Content))
	}
}

func TestCopySharedNoteImageValidation(t *testing.T) {
	key := uuid.NewV4().String() + ".png"

	tests := []struct {
		name   string
		source string
		data   []byte
		code   codes.Code
	}{
		{
			name:   "external URL",
			source: "https://example.com/" + key,
			code:   codes.NotFound,
		},
		{
			name:   "wrong bucket",
			source: "/icons/" + key,
			code:   codes.NotFound,
		},
		{
			name:   "invalid object key",
			source: "/headers/invalid.png",
			code:   codes.NotFound,
		},
		{
			name:   "unsupported content",
			source: "/headers/" + key,
			data:   []byte("not an image"),
			code:   codes.NotFound,
		},
		{
			name:   "image too large",
			source: "/headers/" + key,
			data:   make([]byte, maxSharedCopyImageBytes+1),
			code:   codes.ResourceExhausted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			storage := &copyStorageStub{
				prefix: "headers",
				objects: map[string][]byte{
					key: tt.data,
				},
			}

			var uploads sharedCopyUploads

			_, _, err := copySharedNoteImage(
				context.Background(),
				storage,
				tt.source,
				&uploads,
			)

			require.Error(t, err)
			assert.Equal(t, tt.code, status.Code(err))
			assert.Empty(t, uploads)
			assert.Empty(t, storage.puts)
		})
	}
}

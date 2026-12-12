package delivery

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/mocks"
	"bnn/internal/pkg/utils/ctxutil"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestImportMarkdownCreatesNoteWithBlocks(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	uc := mocks.NewMockUsecase(gomock.NewController(t))

	uc.EXPECT().CreateNote(gomock.Any(), userID, notes.CreateNoteRequest{
		Title: "План",
		InitialBlocks: [][]byte{
			[]byte(`{"type":"heading","text":"Шаги"}`),
			[]byte(`{"type":"checklist","text":"Проверить","checked":false}`),
			[]byte(`{"type":"checklist","text":"Сохранить","checked":true}`),
			[]byte(`{"type":"text","text":"println(1)"}`),
		},
	}).Return(models.Note{ID: noteID}, nil)

	source := []byte("# План\n\n## Шаги\n\n" +
		"- [ ] Проверить\n- [x] Сохранить\n\n" +
		"```go\nprintln(1)\n```\n")
	req := newMarkdownImportRequest(t, userID, "plan.md", source)
	res := httptest.NewRecorder()

	NewHandler(uc).ImportMarkdown(res, req)

	require.Equal(t, http.StatusCreated, res.Code)
	require.Equal(t, "application/json", res.Header().Get("Content-Type"))
	require.Equal(t, "/api/notes/"+noteID.String(), res.Header().Get("Location"))
	require.JSONEq(t,
		`{"id":"`+noteID.String()+`","warnings":["code_block_as_text"]}`,
		res.Body.String(),
	)
}

func TestImportMarkdownRejectsInvalidRequest(t *testing.T) {
	userID := uuid.NewV4()
	for _, tc := range []struct {
		name     string
		userID   uuid.UUID
		filename string
		data     []byte
		status   int
	}{
		{
			name: "unauthenticated", filename: "note.md",
			data: []byte("# План"), status: http.StatusUnauthorized,
		},
		{
			name: "missing file", userID: userID,
			status: http.StatusBadRequest,
		},
		{
			name: "wrong extension", userID: userID, filename: "note.txt",
			data: []byte("# План"), status: http.StatusUnsupportedMediaType,
		},
		{
			name: "oversized file", userID: userID, filename: "note.md",
			data:   bytes.Repeat([]byte("a"), maxMarkdownFileBytes+1),
			status: http.StatusRequestEntityTooLarge,
		},
		{
			name: "empty file", userID: userID, filename: "note.md",
			status: http.StatusUnprocessableEntity,
		},
		{
			name: "invalid UTF-8", userID: userID, filename: "note.md",
			data: []byte{0xff}, status: http.StatusUnprocessableEntity,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			req := newMarkdownImportRequest(t, tc.userID, tc.filename, tc.data)
			res := httptest.NewRecorder()

			NewHandler(uc).ImportMarkdown(res, req)

			require.Equal(t, tc.status, res.Code)
		})
	}
}

func newMarkdownImportRequest(
	t *testing.T,
	userID uuid.UUID,
	filename string,
	data []byte,
) *http.Request {
	t.Helper()

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if filename != "" {
		part, err := form.CreateFormFile("file", filename)
		require.NoError(t, err)
		_, err = part.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, form.Close())

	req := httptest.NewRequest(http.MethodPost, "/api/notes/import/markdown", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	if userID != uuid.Nil {
		req = req.WithContext(ctxutil.WithUserID(req.Context(), userID))
	}
	return req
}

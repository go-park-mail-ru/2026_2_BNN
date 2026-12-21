package delivery

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/importmd"
	"bnn/internal/pkg/notes/mocks"
	"bnn/internal/pkg/utils/ctxutil"

	"github.com/gorilla/mux"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestExportMarkdownCanBeImported(t *testing.T) {
	userID, noteID := uuid.NewV4(), uuid.NewV4()
	unchecked, checked := false, true

	want := []importmd.Block{
		{Type: "heading", Text: "План"},
		{Type: "text", Text: "# Обычный текст с \uE000выделением\uE001."},
		{Type: "numbered", Text: "Первый шаг"},
		{Type: "checklist", Text: "Проверить", Checked: &unchecked},
		{Type: "checklist", Text: "Сохранить", Checked: &checked},
		{Type: "table", Rows: [][]string{{"Имя", "Значение"}, {"x | y", " первая\nвторая "}}},
		{Type: "code", Language: "go", Text: "  println(\"~~~~\")\n"},
	}

	note := models.Note{ID: noteID, Title: "Проверка Markdown", Role: "viewer"}
	for _, block := range want {
		content, err := json.Marshal(block)
		require.NoError(t, err)
		note.Blocks = append(note.Blocks, models.Block{
			ID:      uuid.NewV4(),
			Content: content,
		})
	}
	note.Blocks = append(note.Blocks, models.Block{
		ID:      uuid.NewV4(),
		Content: []byte(`{"type":"text","text":"Старый блок","rows":3,"language":42}`),
	})
	want = append(want, importmd.Block{Type: "text", Text: "Старый блок"})

	uc := mocks.NewMockUsecase(gomock.NewController(t))
	uc.EXPECT().GetNote(gomock.Any(), userID, noteID).Return(note, nil)

	router := mux.NewRouter()
	router.HandleFunc("/api/notes/{id}/export/markdown", NewHandler(uc).ExportMarkdown).
		Methods(http.MethodGet)

	req := httptest.NewRequest(http.MethodGet, "/api/notes/"+noteID.String()+"/export/markdown", nil)
	req = req.WithContext(ctxutil.WithUserID(req.Context(), userID))
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	require.Equal(t, http.StatusOK, res.Code)
	require.Equal(t, "text/markdown; charset=utf-8", res.Header().Get("Content-Type"))
	require.Equal(t, `attachment; filename=note-`+noteID.String()+`.md`, res.Header().Get("Content-Disposition"))

	imported, err := importmd.Parse("export.md", res.Body.Bytes())
	require.NoError(t, err)
	require.Empty(t, imported.Warnings)
	require.Equal(t, note.Title, imported.Title)
	require.Equal(t, want, imported.Blocks)
}

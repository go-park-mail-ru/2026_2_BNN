package delivery

import (
	"context"
	"errors"
	"mime/multipart"
	"testing"

	"bnn/internal/models"
	"bnn/internal/pkg/notes/delivery/http/api"
	"bnn/internal/pkg/notes/mocks"
	"bnn/internal/pkg/utils/ctxutil"

	openapi_types "github.com/oapi-codegen/runtime/types"
	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestUpdateIcon(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	note := models.Note{ID: noteID, CreatedBy: userID, IconImage: "/note-icons/new.png"}

	tests := []struct {
		name     string
		form     func(t *testing.T) *multipart.Reader
		ucErr    error
		callUC   bool
		expected api.UpdateIconResponseObject
	}{
		{name: "ok", form: func(t *testing.T) *multipart.Reader { return headerForm(t, "icon", pngData) }, callUC: true, expected: api.UpdateIcon200JSONResponse(toAPINote(note))},
		{name: "unsupported type", form: func(t *testing.T) *multipart.Reader { return headerForm(t, "icon", pngData) }, callUC: true, ucErr: models.ErrUnsupportedFileType, expected: api.UpdateIcon415Response{}},
		{name: "forbidden", form: func(t *testing.T) *multipart.Reader { return headerForm(t, "icon", pngData) }, callUC: true, ucErr: models.ErrForbidden, expected: api.UpdateIcon403Response{}},
		{name: "not found", form: func(t *testing.T) *multipart.Reader { return headerForm(t, "icon", pngData) }, callUC: true, ucErr: models.ErrNoteNotFound, expected: api.UpdateIcon404Response{}},
		{name: "no file", form: func(t *testing.T) *multipart.Reader { return headerForm(t, "header", pngData) }, expected: api.UpdateIcon400Response{}},
		{name: "too large", form: func(t *testing.T) *multipart.Reader {
			return headerForm(t, "icon", make([]byte, maxIconSize5MB+1))
		}, expected: api.UpdateIcon413Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			if tt.callUC {
				uc.EXPECT().UpdateIcon(gomock.Any(), userID, noteID, pngData, "image/png").Return(note, tt.ucErr)
			}

			req := api.UpdateIconRequestObject{Id: openapi_types.UUID(noteID), Body: tt.form(t)}
			resp, err := NewHandler(uc).UpdateIcon(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}

	noteIcon := toAPINote(note).NoteIcon
	require.NotNil(t, noteIcon)
	assert.Equal(t, api.NoteIconKind("image"), noteIcon.Kind)
	assert.Equal(t, "/note-icons/new.png", *noteIcon.Url)
	assert.Nil(t, noteIcon.Id)
}

func TestSetIconPreset(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	note := models.Note{ID: noteID, CreatedBy: userID, IconPreset: "bookmark", IconColor: "#A98BF0FF"}
	req := api.SetIconPresetRequestObject{
		Id:   openapi_types.UUID(noteID),
		Body: &api.SetIconPresetJSONRequestBody{Id: "bookmark", Background: "#A98BF0FF"},
	}

	tests := []struct {
		name     string
		ucErr    error
		expected api.SetIconPresetResponseObject
	}{
		{name: "ok", expected: api.SetIconPreset200JSONResponse(toAPINote(note))},
		{name: "bad id", ucErr: models.ErrValidation, expected: api.SetIconPreset400Response{}},
		{name: "forbidden", ucErr: models.ErrForbidden, expected: api.SetIconPreset403Response{}},
		{name: "not found", ucErr: models.ErrNoteNotFound, expected: api.SetIconPreset404Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().SetIconPreset(gomock.Any(), userID, noteID, "bookmark", "#A98BF0FF").Return(note, tt.ucErr)

			resp, err := NewHandler(uc).SetIconPreset(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}

	noteIcon := toAPINote(note).NoteIcon
	require.NotNil(t, noteIcon)
	assert.Equal(t, api.NoteIconKind("preset"), noteIcon.Kind)
	assert.Equal(t, "bookmark", *noteIcon.Id)
	assert.Equal(t, "#A98BF0FF", *noteIcon.Background)
	assert.Nil(t, noteIcon.Url)
	assert.Nil(t, toAPINote(models.Note{Icon: "📌"}).NoteIcon)
}

func TestDeleteIcon(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	note := models.Note{ID: noteID, CreatedBy: userID}
	req := api.DeleteIconRequestObject{Id: openapi_types.UUID(noteID)}

	tests := []struct {
		name     string
		ucErr    error
		expected api.DeleteIconResponseObject
	}{
		{name: "ok", expected: api.DeleteIcon200JSONResponse(toAPINote(note))},
		{name: "forbidden", ucErr: models.ErrForbidden, expected: api.DeleteIcon403Response{}},
		{name: "not found", ucErr: models.ErrNoteNotFound, expected: api.DeleteIcon404Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().DeleteIcon(gomock.Any(), userID, noteID).Return(note, tt.ucErr)

			resp, err := NewHandler(uc).DeleteIcon(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}
}

func TestIconsNoUserAndInternalError(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(uc)

	updateResp, err := h.UpdateIcon(context.Background(), api.UpdateIconRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.UpdateIcon401Response{}, updateResp)

	presetResp, err := h.SetIconPreset(context.Background(), api.SetIconPresetRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.SetIconPreset401Response{}, presetResp)

	deleteResp, err := h.DeleteIcon(context.Background(), api.DeleteIconRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.DeleteIcon401Response{}, deleteResp)

	dbErr := errors.New("db is down")
	ctx := ctxutil.WithUserID(context.Background(), uuid.NewV4())

	presetResp, err = h.SetIconPreset(ctx, api.SetIconPresetRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.SetIconPreset400Response{}, presetResp)

	uc.EXPECT().UpdateIcon(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(models.Note{}, dbErr)
	uc.EXPECT().SetIconPreset(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(models.Note{}, dbErr)
	uc.EXPECT().DeleteIcon(gomock.Any(), gomock.Any(), gomock.Any()).Return(models.Note{}, dbErr)

	_, err = h.UpdateIcon(ctx, api.UpdateIconRequestObject{Body: headerForm(t, "icon", pngData)})
	assert.ErrorIs(t, err, dbErr)

	_, err = h.SetIconPreset(ctx, api.SetIconPresetRequestObject{Body: &api.SetIconPresetJSONRequestBody{Id: "bookmark", Background: "#A98BF0FF"}})
	assert.ErrorIs(t, err, dbErr)

	_, err = h.DeleteIcon(ctx, api.DeleteIconRequestObject{})
	assert.ErrorIs(t, err, dbErr)
}

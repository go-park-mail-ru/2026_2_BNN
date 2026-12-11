package delivery

import (
	"bytes"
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

var pngData = []byte("\x89PNG\r\n\x1a\n0000")

func headerForm(t *testing.T, field string, data []byte) *multipart.Reader {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile(field, "cover.png")
	require.NoError(t, err)
	_, err = part.Write(data)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return multipart.NewReader(&buf, w.Boundary())
}

func TestUpdateHeader(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	note := models.Note{ID: noteID, CreatedBy: userID, Header: "/headers/new.png"}

	tests := []struct {
		name     string
		form     func(t *testing.T) *multipart.Reader
		ucErr    error
		callUC   bool
		expected api.UpdateHeaderResponseObject
	}{
		{name: "ok", form: func(t *testing.T) *multipart.Reader { return headerForm(t, "header", pngData) }, callUC: true, expected: api.UpdateHeader200JSONResponse(toAPINote(note))},
		{name: "unsupported type", form: func(t *testing.T) *multipart.Reader { return headerForm(t, "header", pngData) }, callUC: true, ucErr: models.ErrUnsupportedFileType, expected: api.UpdateHeader415Response{}},
		{name: "forbidden", form: func(t *testing.T) *multipart.Reader { return headerForm(t, "header", pngData) }, callUC: true, ucErr: models.ErrForbidden, expected: api.UpdateHeader403Response{}},
		{name: "not found", form: func(t *testing.T) *multipart.Reader { return headerForm(t, "header", pngData) }, callUC: true, ucErr: models.ErrNoteNotFound, expected: api.UpdateHeader404Response{}},
		{name: "no file", form: func(t *testing.T) *multipart.Reader { return headerForm(t, "other", pngData) }, expected: api.UpdateHeader400Response{}},
		{name: "too large", form: func(t *testing.T) *multipart.Reader {
			return headerForm(t, "header", make([]byte, maxHeaderSize5MB+1))
		}, expected: api.UpdateHeader413Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			if tt.callUC {
				uc.EXPECT().UpdateHeader(gomock.Any(), userID, noteID, pngData, "image/png").Return(note, tt.ucErr)
			}

			req := api.UpdateHeaderRequestObject{Id: openapi_types.UUID(noteID), Body: tt.form(t)}
			resp, err := NewHandler(uc).UpdateHeader(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}
}

func TestDeleteHeader(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	note := models.Note{ID: noteID, CreatedBy: userID}
	req := api.DeleteHeaderRequestObject{Id: openapi_types.UUID(noteID)}

	tests := []struct {
		name     string
		ucErr    error
		expected api.DeleteHeaderResponseObject
	}{
		{name: "ok", expected: api.DeleteHeader200JSONResponse(toAPINote(note))},
		{name: "forbidden", ucErr: models.ErrForbidden, expected: api.DeleteHeader403Response{}},
		{name: "not found", ucErr: models.ErrNoteNotFound, expected: api.DeleteHeader404Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().DeleteHeader(gomock.Any(), userID, noteID).Return(note, tt.ucErr)

			resp, err := NewHandler(uc).DeleteHeader(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}
}

func TestSetHeaderPreset(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	note := models.Note{ID: noteID, CreatedBy: userID, CoverPreset: "lagoon", CoverColor: "#73B0FFFF"}
	req := api.SetHeaderPresetRequestObject{
		Id:   openapi_types.UUID(noteID),
		Body: &api.SetHeaderPresetJSONRequestBody{PresetId: "lagoon", Color: "#73B0FFFF"},
	}

	tests := []struct {
		name     string
		ucErr    error
		expected api.SetHeaderPresetResponseObject
	}{
		{name: "ok", expected: api.SetHeaderPreset200JSONResponse(toAPINote(note))},
		{name: "unknown preset", ucErr: models.ErrValidation, expected: api.SetHeaderPreset400Response{}},
		{name: "forbidden", ucErr: models.ErrForbidden, expected: api.SetHeaderPreset403Response{}},
		{name: "not found", ucErr: models.ErrNoteNotFound, expected: api.SetHeaderPreset404Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().SetHeaderPreset(gomock.Any(), userID, noteID, "lagoon", "#73B0FFFF").Return(note, tt.ucErr)

			resp, err := NewHandler(uc).SetHeaderPreset(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}

	cover := toAPINote(note).Cover
	require.NotNil(t, cover)
	assert.Equal(t, api.NoteCoverKind("preset"), cover.Kind)
	assert.Equal(t, "lagoon", *cover.PresetId)
	assert.Equal(t, "#73B0FFFF", *cover.Color)
	assert.Nil(t, cover.Url)
	assert.Nil(t, toAPINote(models.Note{}).Cover)
}

func TestHeadersNoUserAndInternalError(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(uc)

	updateResp, err := h.UpdateHeader(context.Background(), api.UpdateHeaderRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.UpdateHeader401Response{}, updateResp)

	presetResp, err := h.SetHeaderPreset(context.Background(), api.SetHeaderPresetRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.SetHeaderPreset401Response{}, presetResp)

	deleteResp, err := h.DeleteHeader(context.Background(), api.DeleteHeaderRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.DeleteHeader401Response{}, deleteResp)

	dbErr := errors.New("db is down")
	ctx := ctxutil.WithUserID(context.Background(), uuid.NewV4())

	presetResp, err = h.SetHeaderPreset(ctx, api.SetHeaderPresetRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.SetHeaderPreset400Response{}, presetResp)

	uc.EXPECT().SetHeaderPreset(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(models.Note{}, dbErr)
	_, err = h.SetHeaderPreset(ctx, api.SetHeaderPresetRequestObject{Body: &api.SetHeaderPresetJSONRequestBody{PresetId: "lagoon", Color: "#73B0FFFF"}})
	assert.ErrorIs(t, err, dbErr)
	uc.EXPECT().UpdateHeader(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(models.Note{}, dbErr)
	uc.EXPECT().DeleteHeader(gomock.Any(), gomock.Any(), gomock.Any()).Return(models.Note{}, dbErr)

	_, err = h.UpdateHeader(ctx, api.UpdateHeaderRequestObject{Body: headerForm(t, "header", pngData)})
	assert.ErrorIs(t, err, dbErr)

	_, err = h.DeleteHeader(ctx, api.DeleteHeaderRequestObject{})
	assert.ErrorIs(t, err, dbErr)
}

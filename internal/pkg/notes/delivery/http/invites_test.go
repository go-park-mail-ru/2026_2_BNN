package delivery

import (
	"context"
	"errors"
	"testing"
	"time"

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

func TestGetInviteLink(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	link := &models.NoteInviteLink{URL: "https://example.test/invite/abc", Role: "editor", ExpiresAt: time.Now().UTC()}
	req := api.GetInviteLinkRequestObject{Id: openapi_types.UUID(noteID)}

	tests := []struct {
		name     string
		link     *models.NoteInviteLink
		ucErr    error
		expected api.GetInviteLinkResponseObject
	}{
		{name: "ok", link: link, expected: api.GetInviteLink200JSONResponse(toAPIInviteLink(link))},
		{name: "no link", expected: api.GetInviteLink200JSONResponse(api.InviteLinkResponse{})},
		{name: "forbidden", ucErr: models.ErrForbidden, expected: api.GetInviteLink403Response{}},
		{name: "not found", ucErr: models.ErrNoteNotFound, expected: api.GetInviteLink404Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().GetInviteLink(gomock.Any(), userID, noteID).Return(tt.link, tt.ucErr)

			resp, err := NewHandler(uc).GetInviteLink(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}
}

func TestRotateInviteLink(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	link := &models.NoteInviteLink{URL: "https://example.test/invite/new", Role: "viewer", ExpiresAt: time.Now().UTC()}
	req := api.RotateInviteLinkRequestObject{Id: openapi_types.UUID(noteID)}

	tests := []struct {
		name     string
		ucErr    error
		expected api.RotateInviteLinkResponseObject
	}{
		{name: "ok", expected: api.RotateInviteLink200JSONResponse(toAPIInviteLink(link))},
		{name: "forbidden", ucErr: models.ErrForbidden, expected: api.RotateInviteLink403Response{}},
		{name: "not found", ucErr: models.ErrNoteNotFound, expected: api.RotateInviteLink404Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().RotateInviteLink(gomock.Any(), userID, noteID).Return(link, tt.ucErr)

			resp, err := NewHandler(uc).RotateInviteLink(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}
}

func TestRevokeInviteLink(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	req := api.RevokeInviteLinkRequestObject{Id: openapi_types.UUID(noteID)}

	tests := []struct {
		name     string
		ucErr    error
		expected api.RevokeInviteLinkResponseObject
	}{
		{name: "ok", expected: api.RevokeInviteLink204Response{}},
		{name: "forbidden", ucErr: models.ErrForbidden, expected: api.RevokeInviteLink403Response{}},
		{name: "not found", ucErr: models.ErrNoteNotFound, expected: api.RevokeInviteLink404Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().RevokeInviteLink(gomock.Any(), userID, noteID).Return(tt.ucErr)

			resp, err := NewHandler(uc).RevokeInviteLink(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}
}

func TestAcceptNoteInvite(t *testing.T) {
	userID := uuid.NewV4()
	noteID := uuid.NewV4()
	req := api.AcceptNoteInviteRequestObject{Token: "token"}

	tests := []struct {
		name     string
		ucErr    error
		expected api.AcceptNoteInviteResponseObject
	}{
		{name: "ok", expected: api.AcceptNoteInvite200JSONResponse{NoteId: openapi_types.UUID(noteID), Role: api.NoteInviteAcceptanceRole("editor")}},
		{name: "forbidden", ucErr: models.ErrForbidden, expected: api.AcceptNoteInvite403Response{}},
		{name: "not found", ucErr: models.ErrNoteInviteNotFound, expected: api.AcceptNoteInvite404Response{}},
		{name: "gone", ucErr: models.ErrNoteInviteGone, expected: api.AcceptNoteInvite410Response{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := mocks.NewMockUsecase(gomock.NewController(t))
			uc.EXPECT().AcceptNoteInvite(gomock.Any(), userID, "token").Return(models.NoteInviteAcceptance{NoteID: noteID, Role: "editor"}, tt.ucErr)

			resp, err := NewHandler(uc).AcceptNoteInvite(ctxutil.WithUserID(context.Background(), userID), req)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, resp)
		})
	}
}

func TestInvitesNoUserAndInternalError(t *testing.T) {
	uc := mocks.NewMockUsecase(gomock.NewController(t))
	h := NewHandler(uc)
	ctx := context.Background()

	getResp, err := h.GetInviteLink(ctx, api.GetInviteLinkRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.GetInviteLink401Response{}, getResp)

	rotateResp, err := h.RotateInviteLink(ctx, api.RotateInviteLinkRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.RotateInviteLink401Response{}, rotateResp)

	revokeResp, err := h.RevokeInviteLink(ctx, api.RevokeInviteLinkRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.RevokeInviteLink401Response{}, revokeResp)

	acceptResp, err := h.AcceptNoteInvite(ctx, api.AcceptNoteInviteRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.AcceptNoteInvite401Response{}, acceptResp)

	dbErr := errors.New("db is down")
	ctx = ctxutil.WithUserID(ctx, uuid.NewV4())
	uc.EXPECT().GetInviteLink(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, dbErr)
	uc.EXPECT().RotateInviteLink(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, dbErr)
	uc.EXPECT().RevokeInviteLink(gomock.Any(), gomock.Any(), gomock.Any()).Return(dbErr)
	uc.EXPECT().AcceptNoteInvite(gomock.Any(), gomock.Any(), gomock.Any()).Return(models.NoteInviteAcceptance{}, dbErr)

	_, err = h.GetInviteLink(ctx, api.GetInviteLinkRequestObject{})
	assert.ErrorIs(t, err, dbErr)
	_, err = h.RotateInviteLink(ctx, api.RotateInviteLinkRequestObject{})
	assert.ErrorIs(t, err, dbErr)
	_, err = h.RevokeInviteLink(ctx, api.RevokeInviteLinkRequestObject{})
	assert.ErrorIs(t, err, dbErr)
	_, err = h.AcceptNoteInvite(ctx, api.AcceptNoteInviteRequestObject{})
	assert.ErrorIs(t, err, dbErr)
}

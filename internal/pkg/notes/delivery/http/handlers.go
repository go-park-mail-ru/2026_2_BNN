package delivery

import (
	"context"
	"encoding/json"
	"errors"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/delivery/http/api"
	"bnn/internal/pkg/utils/ctxutil"

	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

type Handler struct {
	uc notes.Usecase
}

func NewHandler(uc notes.Usecase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) ListNotes(ctx context.Context, req api.ListNotesRequestObject) (api.ListNotesResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.ListNotes401Response{}, nil
	}

	limit := int64(10)
	if req.Params.Limit != nil {
		limit = int64(*req.Params.Limit)
		if limit < 1 || limit > 100 {
			return api.ListNotes400Response{}, nil
		}
	}

	offset := int64(0)
	if req.Params.Offset != nil {
		offset = int64(*req.Params.Offset)
		if offset < 0 {
			return api.ListNotes400Response{}, nil
		}
	}

	notesList, err := h.uc.GetNotes(ctx, userID, limit, offset)
	if err != nil {
		return nil, err
	}

	apiNotes := make([]api.Note, 0, len(notesList))
	for _, n := range notesList {
		apiNotes = append(apiNotes, toAPINote(n))
	}
	return api.ListNotes200JSONResponse(apiNotes), nil
}

func (h *Handler) GetNote(ctx context.Context, req api.GetNoteRequestObject) (api.GetNoteResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.GetNote401Response{}, nil
	}

	note, err := h.uc.GetNote(ctx, userID, uuid.UUID(req.Id))
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.GetNote404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetNote200JSONResponse(toAPINote(note)), nil
}

func (h *Handler) CreateNote(ctx context.Context, req api.CreateNoteRequestObject) (api.CreateNoteResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.CreateNote401Response{}, nil
	}

	var parentNoteID *uuid.UUID
	if req.Body.ParentNoteId != nil {
		id := uuid.UUID(*req.Body.ParentNoteId)
		parentNoteID = &id
	}

	title := ""
	if req.Body.Title != nil {
		title = *req.Body.Title
	}

	note, err := h.uc.CreateNote(ctx, userID, notes.CreateNoteRequest{
		Title:        title,
		ParentNoteID: parentNoteID,
		Icon:         req.Body.Icon,
	})
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.CreateNote404Response{}, nil
	}
	if errors.Is(err, models.ErrValidation) {
		return api.CreateNote400Response{}, nil
	}
	if err != nil {
		return nil, err
	}

	return api.CreateNote201JSONResponse(toAPINote(note)), nil
}

func (h *Handler) UpdateNote(ctx context.Context, req api.UpdateNoteRequestObject) (api.UpdateNoteResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.UpdateNote401Response{}, nil
	}

	blocks := make([]notes.BlockInput, 0, len(req.Body.Blocks))
	for _, b := range req.Body.Blocks {
		var id *uuid.UUID
		if b.Id != nil {
			uid := uuid.UUID(*b.Id)
			id = &uid
		}
		contentBytes, err := json.Marshal(b.Content)
		if err != nil {
			return api.UpdateNote400Response{}, nil
		}
		blocks = append(blocks, notes.BlockInput{ID: id, Content: contentBytes})
	}

	var tagIDs []uuid.UUID
	if req.Body.TagIds != nil {
		tagIDs = make([]uuid.UUID, 0, len(*req.Body.TagIds))
		for _, id := range *req.Body.TagIds {
			tagIDs = append(tagIDs, uuid.UUID(id))
		}
	}

	note, err := h.uc.UpdateNote(ctx, userID, uuid.UUID(req.Id), notes.UpdateNoteRequest{
		ExpectedVersion:   req.Body.ExpectedVersion,
		Title:             req.Body.Title,
		Icon:              req.Body.Icon,
		Blocks:            blocks,
		TagIDs:            tagIDs,
		ExpectedUpdatedAt: req.Body.ExpectedUpdatedAt,
	})
	if errors.Is(err, models.ErrForbidden) {
		return api.UpdateNote403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteConflict) {
		return api.UpdateNote409Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.UpdateNote404Response{}, nil
	}
	if errors.Is(err, models.ErrBlockNotFound) || errors.Is(err, models.ErrTagNotFound) || errors.Is(err, models.ErrValidation) {
		return api.UpdateNote400Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.UpdateNote200JSONResponse(toAPINote(note)), nil
}

func (h *Handler) DeleteNote(ctx context.Context, req api.DeleteNoteRequestObject) (api.DeleteNoteResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.DeleteNote401Response{}, nil
	}

	err := h.uc.DeleteNote(ctx, userID, uuid.UUID(req.Id))
	if errors.Is(err, models.ErrForbidden) {
		return api.DeleteNote403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.DeleteNote404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.DeleteNote204Response{}, nil
}

func toAPINote(n models.Note) api.Note {
	var attachments *[]api.Attachment
	if n.Attachments != nil {
		items := make([]api.Attachment, 0, len(n.Attachments))
		for _, a := range n.Attachments {
			items = append(items, api.Attachment{Id: openapi_types.UUID(a.ID), BlockId: openapi_types.UUID(a.BlockID), Url: "/api/attachments/" + a.ID.String()})
		}
		attachments = &items
	}
	var blocks *[]api.Block
	if n.Blocks != nil {
		apiBlocks := make([]api.Block, 0, len(n.Blocks))
		for _, b := range n.Blocks {
			apiBlocks = append(apiBlocks, toAPIBlock(b))
		}
		blocks = &apiBlocks
	}

	var tags *[]api.Tag
	if n.Tags != nil {
		apiTags := make([]api.Tag, 0, len(n.Tags))
		for _, t := range n.Tags {
			apiTags = append(apiTags, toAPITag(t))
		}
		tags = &apiTags
	}

	var parentNoteID *openapi_types.UUID
	if n.ParentNoteID != nil {
		id := openapi_types.UUID(*n.ParentNoteID)
		parentNoteID = &id
	}

	var header *string
	if n.Header != "" {
		header = &n.Header
	}
	var icon *string
	if n.Icon != "" {
		icon = &n.Icon
	}

	return api.Note{
		Attachments:  attachments,
		Version:      optionalVersion(n.Version),
		OrderVersion: optionalVersion(n.OrderVersion),
		Role:         optionalRole(n.Role),
		Id:           openapi_types.UUID(n.ID),
		ParentNoteId: parentNoteID,
		CreatedBy:    openapi_types.UUID(n.CreatedBy),
		Title:        n.Title,
		Header:       header,
		Cover:        toAPICover(n),
		Icon:         icon,
		NoteIcon:     toAPINoteIcon(n),
		Blocks:       blocks,
		Tags:         tags,
		CreatedAt:    n.CreatedAt,
		UpdatedAt:    n.UpdatedAt,
	}
}

func toAPICover(n models.Note) *api.NoteCover {
	cover := notes.NoteCover(n)
	if cover == nil {
		return nil
	}
	return &api.NoteCover{
		Kind:     api.NoteCoverKind(cover.Kind),
		PresetId: lo.EmptyableToPtr(cover.PresetID),
		Color:    lo.EmptyableToPtr(cover.Color),
		Url:      lo.EmptyableToPtr(cover.URL),
	}
}

func toAPINoteIcon(n models.Note) *api.NoteIcon {
	noteIcon := notes.NoteIcon(n)
	if noteIcon == nil {
		return nil
	}
	return &api.NoteIcon{
		Kind:       api.NoteIconKind(noteIcon.Kind),
		Id:         lo.EmptyableToPtr(noteIcon.ID),
		Background: lo.EmptyableToPtr(noteIcon.Background),
		Url:        lo.EmptyableToPtr(noteIcon.URL),
	}
}

func optionalVersion(version int64) *int64 {
	if version == 0 {
		return nil
	}
	return &version
}

func optionalRole(role string) *string {
	if role == "" {
		return nil
	}
	return &role
}

func toAPIBlock(b models.Block) api.Block {
	var content map[string]interface{}
	if len(b.Content) > 0 {
		if err := json.Unmarshal(b.Content, &content); err != nil {
			var raw any
			if errAny := json.Unmarshal(b.Content, &raw); errAny == nil {
				content = map[string]interface{}{"value": raw}
			}
		}
	}
	return api.Block{
		Version:   b.Version,
		Id:        openapi_types.UUID(b.ID),
		Content:   content,
		CreatedAt: b.CreatedAt,
		UpdatedAt: b.UpdatedAt,
	}
}

func toAPITag(t models.Tag) api.Tag {
	return api.Tag{
		Id:        openapi_types.UUID(t.ID),
		Name:      t.Name,
		Color:     t.Color,
		CreatedAt: t.CreatedAt,
		UpdatedAt: t.UpdatedAt,
	}
}

func (h *Handler) AddFavorite(ctx context.Context, req api.AddFavoriteRequestObject) (api.AddFavoriteResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.AddFavorite401Response{}, nil
	}
	noteID := uuid.UUID(req.Id)

	err := h.uc.AddFavorite(ctx, userID, noteID)
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.AddFavorite404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.AddFavorite204Response{}, nil
}

func (h *Handler) RemoveFavorite(ctx context.Context, req api.RemoveFavoriteRequestObject) (api.RemoveFavoriteResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.RemoveFavorite401Response{}, nil
	}
	noteID := uuid.UUID(req.Id)

	err := h.uc.RemoveFavorite(ctx, userID, noteID)
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.RemoveFavorite404Response{}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.RemoveFavorite204Response{}, nil
}

func (h *Handler) ListFavorites(ctx context.Context, req api.ListFavoritesRequestObject) (api.ListFavoritesResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.ListFavorites401Response{}, nil
	}

	notesList, err := h.uc.GetFavorites(ctx, userID)
	if err != nil {
		return nil, err
	}

	apiNotes := make([]api.Note, 0, len(notesList))
	for _, n := range notesList {
		apiNotes = append(apiNotes, toAPINote(n))
	}
	return api.ListFavorites200JSONResponse(apiNotes), nil
}

func (h *Handler) ListCollaborators(ctx context.Context, request api.ListCollaboratorsRequestObject) (api.ListCollaboratorsResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.ListCollaborators401Response{}, nil
	}

	collaborators, err := h.uc.GetCollaborators(ctx, userID, uuid.UUID(request.Id))
	if errors.Is(err, models.ErrForbidden) {
		return api.ListCollaborators403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) {
		return api.ListCollaborators404Response{}, nil
	}
	if err != nil {
		return nil, err
	}

	items := make([]api.Collaborator, 0, len(collaborators))
	for _, c := range collaborators {
		items = append(items, api.Collaborator{
			UserId:    openapi_types.UUID(c.UserID),
			Login:     c.Login,
			AvatarUrl: lo.EmptyableToPtr(c.Avatar),
			Role:      api.CollaboratorRole(c.Role),
		})
	}
	return api.ListCollaborators200JSONResponse{Items: items}, nil
}

func (h *Handler) AddCollaborator(ctx context.Context, request api.AddCollaboratorRequestObject) (api.AddCollaboratorResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.AddCollaborator401Response{}, nil
	}

	err := h.uc.AddCollaborator(ctx, userID, uuid.UUID(request.Id), request.Body.Login, string(request.Body.Role))
	if errors.Is(err, models.ErrValidation) {
		return api.AddCollaborator400Response{}, nil
	}
	if errors.Is(err, models.ErrForbidden) {
		return api.AddCollaborator403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) || errors.Is(err, models.ErrUserNotFound) {
		return api.AddCollaborator404Response{}, nil
	}
	if err != nil {
		return nil, err
	}

	return api.AddCollaborator201Response{}, nil
}

func (h *Handler) RemoveCollaborator(ctx context.Context, request api.RemoveCollaboratorRequestObject) (api.RemoveCollaboratorResponseObject, error) {
	userID, ok := ctxutil.GetUserID(ctx)
	if !ok {
		return api.RemoveCollaborator401Response{}, nil
	}

	err := h.uc.RemoveCollaborator(ctx, userID, uuid.UUID(request.Id), uuid.UUID(request.UserId))
	if errors.Is(err, models.ErrValidation) {
		return api.RemoveCollaborator400Response{}, nil
	}
	if errors.Is(err, models.ErrForbidden) {
		return api.RemoveCollaborator403Response{}, nil
	}
	if errors.Is(err, models.ErrNoteNotFound) || errors.Is(err, models.ErrUserNotFound) {
		return api.RemoveCollaborator404Response{}, nil
	}
	if err != nil {
		return nil, err
	}

	return api.RemoveCollaborator204Response{}, nil
}

package grpc

import (
	"context"
	"sync"
	"time"

	grpcgo "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/notes/delivery/grpc/convert"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"
	"bnn/internal/pkg/utils/grpcerr"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Handler struct {
	gen.UnimplementedNotesServer
	uc notes.Usecase

	changeMu   sync.Mutex
	changeSubs map[chan *gen.NoteChange]struct{}
}

func NewHandler(uc notes.Usecase) *Handler {
	return &Handler{
		uc:         uc,
		changeSubs: make(map[chan *gen.NoteChange]struct{}),
	}
}

func (h *Handler) GetNote(ctx context.Context, in *gen.NoteRequest) (*gen.Note, error) {
	userID, noteID, err := parseNoteRequest(in)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	note, err := h.uc.GetNote(ctx, userID, noteID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return convert.NoteToProto(note), nil
}

func (h *Handler) GetNotes(ctx context.Context, in *gen.GetNotesRequest) (*gen.NotesResponse, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	list, err := h.uc.GetNotes(ctx, userID, in.GetLimit(), in.GetOffset())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return toNotesResponse(list), nil
}

func (h *Handler) CreateNote(ctx context.Context, in *gen.CreateNoteRequest) (*gen.Note, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	parentNoteID, err := grpcconv.ParseOptionalUUID(in.ParentNoteId)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	note, err := h.uc.CreateNote(ctx, userID, notes.CreateNoteRequest{
		Title:         in.GetTitle(),
		ParentNoteID:  parentNoteID,
		Icon:          in.Icon,
		InitialBlocks: in.GetInitialBlocks(),
	})
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return convert.NoteToProto(note), nil
}

func (h *Handler) UpdateNote(ctx context.Context, in *gen.UpdateNoteRequest) (*gen.Note, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	noteID, err := grpcconv.ParseUUID(in.GetNoteId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	blocks := make([]notes.BlockInput, 0, len(in.GetBlocks()))
	for _, b := range in.GetBlocks() {
		id, err := grpcconv.ParseOptionalUUID(b.Id)
		if err != nil {
			return nil, grpcerr.ToStatus(err)
		}
		blocks = append(blocks, notes.BlockInput{ID: id, Content: b.GetContent()})
	}

	var tagIDs []uuid.UUID
	if in.GetTagIds() != nil {
		tagIDs = make([]uuid.UUID, 0, len(in.GetTagIds().GetIds()))
		for _, raw := range in.GetTagIds().GetIds() {
			id, err := grpcconv.ParseUUID(raw)
			if err != nil {
				return nil, grpcerr.ToStatus(err)
			}
			tagIDs = append(tagIDs, id)
		}
	}

	note, err := h.uc.UpdateNote(ctx, userID, noteID, notes.UpdateNoteRequest{
		ExpectedVersion:   in.GetExpectedVersion(),
		Title:             in.GetTitle(),
		Icon:              in.Icon,
		Blocks:            blocks,
		TagIDs:            tagIDs,
		ExpectedUpdatedAt: grpcconv.OptionalTimeFromProto(in.GetExpectedUpdatedAt()),
	})
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	h.publishNoteChange(noteID)
	return convert.NoteToProto(note), nil
}

func (h *Handler) UpdateHeader(ctx context.Context, in *gen.UpdateHeaderRequest) (*gen.Note, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	noteID, err := grpcconv.ParseUUID(in.GetNoteId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	note, err := h.uc.UpdateHeader(ctx, userID, noteID, in.GetData(), in.GetContentType())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	h.publishNoteChange(noteID)
	return convert.NoteToProto(note), nil
}

func (h *Handler) SetHeaderPreset(ctx context.Context, in *gen.SetHeaderPresetRequest) (*gen.Note, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	noteID, err := grpcconv.ParseUUID(in.GetNoteId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	note, err := h.uc.SetHeaderPreset(ctx, userID, noteID, in.GetPresetId(), in.GetColor())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	h.publishNoteChange(noteID)
	return convert.NoteToProto(note), nil
}

func (h *Handler) DeleteHeader(ctx context.Context, in *gen.NoteRequest) (*gen.Note, error) {
	userID, noteID, err := parseNoteRequest(in)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	note, err := h.uc.DeleteHeader(ctx, userID, noteID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	h.publishNoteChange(noteID)
	return convert.NoteToProto(note), nil
}

func (h *Handler) DeleteNote(ctx context.Context, in *gen.NoteRequest) (*emptypb.Empty, error) {
	userID, noteID, err := parseNoteRequest(in)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	if err := h.uc.DeleteNote(ctx, userID, noteID); err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	h.publishNoteChange(noteID)
	return &emptypb.Empty{}, nil
}

func (h *Handler) AddFavorite(ctx context.Context, in *gen.NoteRequest) (*emptypb.Empty, error) {
	userID, noteID, err := parseNoteRequest(in)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	if err := h.uc.AddFavorite(ctx, userID, noteID); err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return &emptypb.Empty{}, nil
}

func (h *Handler) RemoveFavorite(ctx context.Context, in *gen.NoteRequest) (*emptypb.Empty, error) {
	userID, noteID, err := parseNoteRequest(in)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	if err := h.uc.RemoveFavorite(ctx, userID, noteID); err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return &emptypb.Empty{}, nil
}

func (h *Handler) GetFavorites(ctx context.Context, in *gen.UserRequest) (*gen.NotesResponse, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	list, err := h.uc.GetFavorites(ctx, userID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return toNotesResponse(list), nil
}

func parseNoteRequest(in *gen.NoteRequest) (uuid.UUID, uuid.UUID, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}

	noteID, err := grpcconv.ParseUUID(in.GetNoteId())
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}

	return userID, noteID, nil
}

func toNotesResponse(list []models.Note) *gen.NotesResponse {
	return &gen.NotesResponse{
		Notes: lo.Map(list, func(n models.Note, _ int) *gen.Note { return convert.NoteToProto(n) }),
	}
}

func (h *Handler) CheckAccess(ctx context.Context, req *gen.CheckAccessRequest) (*gen.CheckAccessResponse, error) {
	userID, err := uuid.FromString(req.UserId)
	if err != nil {
		return nil, grpcerr.ToStatus(models.ErrValidation)
	}
	noteID, err := uuid.FromString(req.NoteId)
	if err != nil {
		return nil, grpcerr.ToStatus(models.ErrValidation)
	}

	role, err := h.uc.CheckAccess(ctx, userID, noteID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return &gen.CheckAccessResponse{Role: role}, nil
}

func (h *Handler) AddCollaborator(ctx context.Context, req *gen.AddCollaboratorRequest) (*emptypb.Empty, error) {
	userID, err := uuid.FromString(req.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(models.ErrValidation)
	}
	noteID, err := uuid.FromString(req.GetNoteId())
	if err != nil {
		return nil, grpcerr.ToStatus(models.ErrValidation)
	}

	err = h.uc.AddCollaborator(ctx, userID, noteID, req.GetLogin(), req.GetRole())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	h.publishNoteChange(noteID)
	return &emptypb.Empty{}, nil
}

func (h *Handler) RemoveCollaborator(ctx context.Context, req *gen.RemoveCollaboratorRequest) (*emptypb.Empty, error) {
	userID, err := uuid.FromString(req.UserId)
	if err != nil {
		return nil, grpcerr.ToStatus(models.ErrValidation)
	}
	noteID, err := uuid.FromString(req.NoteId)
	if err != nil {
		return nil, grpcerr.ToStatus(models.ErrValidation)
	}
	targetID, err := uuid.FromString(req.TargetUserId)
	if err != nil {
		return nil, grpcerr.ToStatus(models.ErrValidation)
	}

	err = h.uc.RemoveCollaborator(ctx, userID, noteID, targetID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	h.publishNoteChange(noteID)
	return &emptypb.Empty{}, nil
}

func (h *Handler) GetCollaborators(ctx context.Context, req *gen.NoteRequest) (*gen.CollaboratorsResponse, error) {
	userID, err := uuid.FromString(req.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(models.ErrValidation)
	}
	noteID, err := uuid.FromString(req.GetNoteId())
	if err != nil {
		return nil, grpcerr.ToStatus(models.ErrValidation)
	}

	collaborators, err := h.uc.GetCollaborators(ctx, userID, noteID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}
	return &gen.CollaboratorsResponse{Collaborators: convert.CollaboratorsToProto(collaborators)}, nil
}

func (h *Handler) GetNoteUpdates(ctx context.Context, req *gen.GetNoteUpdatesRequest) (*gen.GetNoteUpdatesResponse, error) {
	noteID, err := uuid.FromString(req.GetNoteId())
	if err != nil {
		return nil, grpcerr.ToStatus(models.ErrValidation)
	}

	var since *time.Time
	if req.GetSince() != nil {
		t := req.GetSince().AsTime()
		since = &t
	}

	updatedAt, blocks, err := h.uc.GetNoteUpdates(ctx, noteID, since)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	protoBlocks := make([]*gen.Block, 0, len(blocks))
	for _, b := range blocks {
		protoBlocks = append(protoBlocks, convert.BlockToProto(b))
	}

	return &gen.GetNoteUpdatesResponse{
		UpdatedAt: timestamppb.New(updatedAt),
		Blocks:    protoBlocks,
	}, nil
}

func (h *Handler) GetNoteUpdatedAt(ctx context.Context, req *gen.GetNoteUpdatedAtRequest) (*gen.GetNoteUpdatedAtResponse, error) {
	noteID, err := uuid.FromString(req.GetNoteId())
	if err != nil {
		return nil, grpcerr.ToStatus(models.ErrValidation)
	}

	updatedAt, err := h.uc.GetNoteUpdatedAt(ctx, noteID)
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	return &gen.GetNoteUpdatedAtResponse{
		UpdatedAt: timestamppb.New(updatedAt),
	}, nil
}

func (h *Handler) SetChecklistItem(ctx context.Context, in *gen.SetChecklistItemRequest) (*emptypb.Empty, error) {
	userID, err := grpcconv.ParseUUID(in.GetUserId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	noteID, err := grpcconv.ParseUUID(in.GetNoteId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	blockID, err := grpcconv.ParseUUID(in.GetBlockId())
	if err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	if err := h.uc.SetChecklistItem(ctx, userID, noteID, blockID, in.GetChecked()); err != nil {
		return nil, grpcerr.ToStatus(err)
	}

	h.publishNoteChange(noteID)
	return &emptypb.Empty{}, nil
}

func (h *Handler) publishNoteChange(noteID uuid.UUID) {
	h.publishChange(&gen.NoteChange{NoteId: noteID.String()})
}

func (h *Handler) publishChange(event *gen.NoteChange) {
	h.changeMu.Lock()
	defer h.changeMu.Unlock()

	for updates := range h.changeSubs {
		select {
		case updates <- event:
		default:
			delete(h.changeSubs, updates)
			close(updates)
		}
	}
}

func (h *Handler) WatchNoteChanges(
	_ *emptypb.Empty,
	stream grpcgo.ServerStreamingServer[gen.NoteChange],
) error {
	updates := make(chan *gen.NoteChange, 64)

	h.changeMu.Lock()
	h.changeSubs[updates] = struct{}{}
	h.changeMu.Unlock()

	defer func() {
		h.changeMu.Lock()
		delete(h.changeSubs, updates)
		h.changeMu.Unlock()
	}()

	if err := stream.Send(&gen.NoteChange{Resync: true}); err != nil {
		return err
	}

	for {
		select {
		case <-stream.Context().Done():
			return status.FromContextError(stream.Context().Err()).Err()

		case event, ok := <-updates:
			if !ok {
				return status.Error(
					codes.ResourceExhausted,
					"note subscription overflow",
				)
			}

			if err := stream.Send(event); err != nil {
				return err
			}
		}
	}
}

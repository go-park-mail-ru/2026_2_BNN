package convert

import (
	"bnn/internal/models"
	"bnn/internal/pkg/notes/delivery/grpc/gen"
	tagsconvert "bnn/internal/pkg/tags/delivery/grpc/convert"
	tagsgen "bnn/internal/pkg/tags/delivery/grpc/gen"
	"bnn/internal/pkg/utils/grpcconv"

	"github.com/samber/lo"
)

func NoteToProto(n models.Note) *gen.Note {
	return &gen.Note{
		Version:      n.Version,
		OrderVersion: n.OrderVersion,
		Role:         n.Role,
		Attachments: lo.Map(n.Attachments, func(a models.Attachment, _ int) *gen.NoteAttachment {
			return &gen.NoteAttachment{Id: a.ID.String(), BlockId: a.BlockID.String()}
		}),
		Id:           n.ID.String(),
		ParentNoteId: grpcconv.OptionalUUIDToString(n.ParentNoteID),
		Blocks:       lo.Map(n.Blocks, func(b models.Block, _ int) *gen.Block { return BlockToProto(b) }),
		Tags:         lo.Map(n.Tags, func(t models.Tag, _ int) *tagsgen.Tag { return tagsconvert.TagToProto(t) }),
		CreatedBy:    n.CreatedBy.String(),
		Title:        n.Title,
		Header:       n.Header,
		CoverPreset:  n.CoverPreset,
		CoverColor:   n.CoverColor,
		Icon:         n.Icon,
		IconPreset:   n.IconPreset,
		IconColor:    n.IconColor,
		IconImage:    n.IconImage,
		CreatedAt:    grpcconv.TimeToProto(n.CreatedAt),
		UpdatedAt:    grpcconv.TimeToProto(n.UpdatedAt),
	}
}

func NoteFromProto(n *gen.Note) (models.Note, error) {
	id, err := grpcconv.ParseUUID(n.GetId())
	if err != nil {
		return models.Note{}, err
	}

	createdBy, err := grpcconv.ParseUUID(n.GetCreatedBy())
	if err != nil {
		return models.Note{}, err
	}

	parentNoteID, err := grpcconv.ParseOptionalUUID(n.ParentNoteId)
	if err != nil {
		return models.Note{}, err
	}

	note := models.Note{
		Version:      n.GetVersion(),
		OrderVersion: n.GetOrderVersion(),
		Role:         n.GetRole(),
		ID:           id,
		ParentNoteID: parentNoteID,
		CreatedBy:    createdBy,
		Title:        n.GetTitle(),
		Header:       n.GetHeader(),
		CoverPreset:  n.GetCoverPreset(),
		CoverColor:   n.GetCoverColor(),
		Icon:         n.GetIcon(),
		IconPreset:   n.GetIconPreset(),
		IconColor:    n.GetIconColor(),
		IconImage:    n.GetIconImage(),
		CreatedAt:    grpcconv.TimeFromProto(n.GetCreatedAt()),
		UpdatedAt:    grpcconv.TimeFromProto(n.GetUpdatedAt()),
	}

	if len(n.GetBlocks()) > 0 {
		note.Blocks, err = BlocksFromProto(n.GetBlocks())
		if err != nil {
			return models.Note{}, err
		}
	}

	if len(n.GetTags()) > 0 {
		note.Tags, err = tagsconvert.TagsFromProto(n.GetTags())
		if err != nil {
			return models.Note{}, err
		}
	}
	for _, a := range n.GetAttachments() {
		id, err := grpcconv.ParseUUID(a.GetId())
		if err != nil {
			return models.Note{}, err
		}
		blockID, err := grpcconv.ParseUUID(a.GetBlockId())
		if err != nil {
			return models.Note{}, err
		}
		note.Attachments = append(note.Attachments, models.Attachment{ID: id, BlockID: blockID})
	}

	return note, nil
}

func NotesFromProto(list []*gen.Note) ([]models.Note, error) {
	result := make([]models.Note, 0, len(list))
	for _, n := range list {
		note, err := NoteFromProto(n)
		if err != nil {
			return nil, err
		}
		result = append(result, note)
	}

	return result, nil
}

func BlockToProto(b models.Block) *gen.Block {
	return &gen.Block{
		Version:   b.Version,
		Id:        b.ID.String(),
		Content:   b.Content,
		CreatedAt: grpcconv.TimeToProto(b.CreatedAt),
		UpdatedAt: grpcconv.TimeToProto(b.UpdatedAt),
	}
}

func BlocksFromProto(list []*gen.Block) ([]models.Block, error) {
	result := make([]models.Block, 0, len(list))
	for _, b := range list {
		id, err := grpcconv.ParseUUID(b.GetId())
		if err != nil {
			return nil, err
		}
		result = append(result, models.Block{
			Version:   b.GetVersion(),
			ID:        id,
			Content:   b.GetContent(),
			CreatedAt: grpcconv.TimeFromProto(b.GetCreatedAt()),
			UpdatedAt: grpcconv.TimeFromProto(b.GetUpdatedAt()),
		})
	}

	return result, nil
}

func CollaboratorsToProto(list []models.Collaborator) []*gen.Collaborator {
	return lo.Map(list, func(c models.Collaborator, _ int) *gen.Collaborator {
		return &gen.Collaborator{UserId: c.UserID.String(), Login: c.Login, Avatar: c.Avatar, Role: c.Role}
	})
}

func CollaboratorsFromProto(list []*gen.Collaborator) ([]models.Collaborator, error) {
	result := make([]models.Collaborator, 0, len(list))
	for _, c := range list {
		id, err := grpcconv.ParseUUID(c.GetUserId())
		if err != nil {
			return nil, err
		}
		result = append(result, models.Collaborator{UserID: id, Login: c.GetLogin(), Avatar: c.GetAvatar(), Role: c.GetRole()})
	}
	return result, nil
}

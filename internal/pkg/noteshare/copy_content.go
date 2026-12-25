package noteshare

import (
	"encoding/json"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
	"bnn/internal/pkg/utils/grpcerr"

	uuid "github.com/satori/go.uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	maxSharedCopyBlocks = 2000
	maxSharedCopyFiles  = 100
)

type sharedCopySource struct {
	Title    string            `json:"title"`
	Icon     string            `json:"icon"`
	Blocks   []sharedCopyBlock `json:"blocks"`
	Cover    *notes.Cover      `json:"cover"`
	NoteIcon *notes.Icon       `json:"note_icon"`
}

type sharedCopyBlock struct {
	Type         string          `json:"type"`
	Text         string          `json:"text"`
	Checked      bool            `json:"checked"`
	Rows         json.RawMessage `json:"rows"`
	Language     string          `json:"language"`
	AttachmentID string          `json:"attachment_id"`
}

type sharedCopyAttachment struct {
	sourceID   uuid.UUID
	target     models.Attachment
	blockIndex int
}

func encodeSharedCopyBlock(
	block sharedCopyBlock,
	attachmentID uuid.UUID,
) ([]byte, error) {
	content := map[string]any{
		"type": block.Type,
		"text": block.Text,
	}

	switch block.Type {
	case "heading", "subtitle", "bulleted", "numbered",
		"quote", "text":

	case "checklist":
		content["checked"] = block.Checked

	case "table":
		delete(content, "text")
		content["rows"] = block.Rows

	case "code":
		content["language"] = block.Language

	case "image", "file":
		if attachmentID != uuid.Nil {
			content["attachmentId"] = attachmentID.String()
			content["url"] = "/api/attachments/" + attachmentID.String()
		} else {
			content["type"] = "text"

			if block.Text == "" {
				if block.Type == "image" {
					content["text"] = "Изображение недоступно"
				} else {
					content["text"] = "Файл недоступен"
				}
			}
		}

	default:
		content["type"] = "text"
	}

	raw, err := json.Marshal(content)
	if err != nil {
		return nil, err
	}

	if err := notes.ValidateTypedBlock(raw); err != nil {
		return nil, err
	}

	return raw, nil
}

func setSharedCopyAttachmentSize(block *models.Block, size int) error {
	var content map[string]any
	if err := json.Unmarshal(block.Content, &content); err != nil {
		return err
	}

	content["size"] = size
	raw, err := json.Marshal(content)
	if err != nil {
		return err
	}

	block.Content = raw
	return nil
}

func validateSharedCopyBlockSize(blockBytes, totalBytes int) error {
	if blockBytes > notes.MaxOperationContentBytes ||
		totalBytes > notes.MaxOperationsContentBytes {
		return status.Error(
			codes.ResourceExhausted,
			"copied blocks are too large",
		)
	}

	return nil
}

func validateSharedCopyBlockSizes(blocks []models.Block) error {
	totalBytes := 0
	for _, block := range blocks {
		totalBytes += len(block.Content)
		if err := validateSharedCopyBlockSize(len(block.Content), totalBytes); err != nil {
			return err
		}
	}

	return nil
}

func prepareSharedNoteCopy(
	body []byte,
	userID uuid.UUID,
) (models.Note, []sharedCopyAttachment, error) {
	if len(body) > maxSharedNote {
		return models.Note{}, nil, status.Error(
			codes.ResourceExhausted,
			"shared note is too large",
		)
	}

	var source sharedCopySource

	if err := json.Unmarshal(body, &source); err != nil {
		return models.Note{}, nil, grpcerr.ToStatus(err)
	}

	if len(source.Blocks) > maxSharedCopyBlocks {
		return models.Note{}, nil, status.Error(
			codes.ResourceExhausted,
			"too many blocks",
		)
	}

	note := models.Note{
		ID:        uuid.NewV4(),
		CreatedBy: userID,
		Title:     source.Title,
		Icon:      source.Icon,
		Role:      "owner",
		Blocks:    make([]models.Block, 0, len(source.Blocks)),
	}

	if source.Cover != nil {
		switch source.Cover.Kind {
		case "preset":
			note.CoverPreset = source.Cover.PresetID
			note.CoverColor = source.Cover.Color

		case "image":
			note.Header = source.Cover.URL
		}
	}

	if source.NoteIcon != nil {
		switch source.NoteIcon.Kind {
		case "preset":
			note.IconPreset = source.NoteIcon.ID
			note.IconColor = source.NoteIcon.Background

		case "image":
			note.IconImage = source.NoteIcon.URL
		}
	}

	var attachments []sharedCopyAttachment
	totalBytes := 0

	for _, block := range source.Blocks {
		if block.Type == "subnote" {
			continue
		}

		blockID := uuid.NewV4()
		attachmentID := uuid.Nil

		if (block.Type == "image" || block.Type == "file") &&
			block.AttachmentID != "" {
			sourceID, err := uuid.FromString(block.AttachmentID)
			if err != nil || sourceID == uuid.Nil {
				return models.Note{}, nil, status.Error(
					codes.InvalidArgument,
					"invalid attachment id",
				)
			}

			attachmentID = uuid.NewV4()

			attachments = append(attachments, sharedCopyAttachment{
				sourceID:   sourceID,
				blockIndex: len(note.Blocks),
				target: models.Attachment{
					ID:      attachmentID,
					BlockID: blockID,
				},
			})
		}

		raw, err := encodeSharedCopyBlock(block, attachmentID)
		if err != nil {
			return models.Note{}, nil, grpcerr.ToStatus(err)
		}

		totalBytes += len(raw)
		if err := validateSharedCopyBlockSize(len(raw), totalBytes); err != nil {
			return models.Note{}, nil, err
		}

		note.Blocks = append(note.Blocks, models.Block{
			ID:      blockID,
			Content: raw,
		})
	}

	if len(attachments) > maxSharedCopyFiles {
		return models.Note{}, nil, status.Error(
			codes.ResourceExhausted,
			"too many attachments",
		)
	}

	return note, attachments, nil
}

package aitools

import (
	"context"
	"encoding/json"
	"errors"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

const (
	opUpdateBlock = "update_block"
	opDeleteBlock = "delete_block"
	blockText     = "text"
	textKey       = "text"
	typeKey       = "type"
)

var (
	errOneBlock         = errors.New("передай текст одного блока, без пустых строк; чтобы добавить новые блоки, используй add_blocks")
	errBlockNotEditable = errors.New("у этого блока нельзя поменять текст: менять можно только текстовые блоки, не файлы и картинки")
)

var editableBlocks = []string{blockText, blockHeading, blockSubtitle, blockBulleted, blockNumbered, blockChecklist, blockQuote}

type updateBlockArgs struct {
	NoteID   string `json:"note_id" jsonschema:"id заметки"`
	BlockID  string `json:"block_id" jsonschema:"id блока из get_note, указан в конце строки как (block: id)"`
	Markdown string `json:"markdown" jsonschema:"новый текст блока в Markdown, одна строка или абзац"`
}

type blockArgs struct {
	NoteID  string `json:"note_id" jsonschema:"id заметки"`
	BlockID string `json:"block_id" jsonschema:"id блока из get_note, указан в конце строки как (block: id)"`
}

func updateBlock(uc notes.Usecase) runFunc[updateBlockArgs] {
	return func(ctx context.Context, userID uuid.UUID, args updateBlockArgs) (string, error) {
		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return "", errInvalidNoteID
		}

		blockID, err := uuid.FromString(args.BlockID)
		if err != nil {
			return "", errInvalidBlockID
		}

		text, err := markdownToText(args.Markdown)
		if err != nil {
			return "", err
		}

		err = replaceBlockText(ctx, uc, userID, noteID, blockID, text)
		if errors.Is(err, models.ErrNoteConflict) {
			err = replaceBlockText(ctx, uc, userID, noteID, blockID, text)
		}
		if errors.Is(err, errBlockNotEditable) {
			return "", err
		}
		if err != nil {
			return "", toolError(ctx, err)
		}

		return "Готово: текст блока заменён", nil
	}
}

func markdownToText(markdown string) (string, error) {
	blocks, _, err := markdownToBlocks(markdown)
	if err != nil {
		return "", err
	}
	if len(blocks) != 1 {
		return "", errOneBlock
	}

	var content blockContent
	if err := json.Unmarshal(blocks[0], &content); err != nil {
		return "", errInternal
	}

	if content.Type == "table" {
		return tablePlainText(blocks[0])
	}
	return content.Text, nil
}

func replaceBlockText(ctx context.Context, uc notes.Usecase, userID, noteID, blockID uuid.UUID, text string) error {
	note, err := uc.GetNote(ctx, userID, noteID)
	if err != nil {
		return err
	}

	block, ok := lo.Find(note.Blocks, func(b models.Block) bool { return b.ID == blockID })
	if !ok {
		return models.ErrBlockNotFound
	}

	var content map[string]json.RawMessage
	if err := json.Unmarshal(block.Content, &content); err != nil {
		return err
	}
	var blockType string
	if err := json.Unmarshal(content[typeKey], &blockType); err != nil || !lo.Contains(editableBlocks, blockType) {
		return errBlockNotEditable
	}

	content[textKey], err = json.Marshal(text)
	if err != nil {
		return err
	}
	newContent, err := json.Marshal(content)
	if err != nil {
		return err
	}

	_, err = uc.ApplyOperations(ctx, userID, noteID, notes.ApplyOperationsRequest{
		BaseVersion: note.Version,
		RequestID:   uuid.NewV4(),
		Operations: []notes.NoteOperation{{
			Type:                 opUpdateBlock,
			BlockID:              blockID,
			ExpectedBlockVersion: &block.Version,
			Content:              newContent,
		}},
	})
	return err
}

func deleteBlock(uc notes.Usecase) runFunc[blockArgs] {
	return func(ctx context.Context, userID uuid.UUID, args blockArgs) (string, error) {
		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return "", errInvalidNoteID
		}

		blockID, err := uuid.FromString(args.BlockID)
		if err != nil {
			return "", errInvalidBlockID
		}

		err = removeBlock(ctx, uc, userID, noteID, blockID)
		if errors.Is(err, models.ErrNoteConflict) {
			err = removeBlock(ctx, uc, userID, noteID, blockID)
		}
		if err != nil {
			return "", toolError(ctx, err)
		}

		return "Готово: блок удалён", nil
	}
}

func removeBlock(ctx context.Context, uc notes.Usecase, userID, noteID, blockID uuid.UUID) error {
	note, err := uc.GetNote(ctx, userID, noteID)
	if err != nil {
		return err
	}

	block, ok := lo.Find(note.Blocks, func(b models.Block) bool { return b.ID == blockID })
	if !ok {
		return models.ErrBlockNotFound
	}

	_, err = uc.ApplyOperations(ctx, userID, noteID, notes.ApplyOperationsRequest{
		BaseVersion:          note.Version,
		RequestID:            uuid.NewV4(),
		ExpectedOrderVersion: &note.OrderVersion,
		Operations: []notes.NoteOperation{{
			Type:                 opDeleteBlock,
			BlockID:              blockID,
			ExpectedBlockVersion: &block.Version,
		}},
	})
	return err
}

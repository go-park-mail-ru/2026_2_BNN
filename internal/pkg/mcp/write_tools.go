package mcp

import (
	"context"
	"errors"
	"strconv"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

const opInsertBlock = "insert_block"

var (
	errInvalidParentID     = errors.New("parent_note_id должен быть id заметки из list_notes")
	errInvalidAfterBlockID = errors.New("after_block_id должен быть id блока из get_note, он указан в конце строки как (block: id)")
)

type createNoteArgs struct {
	Title        string `json:"title" jsonschema:"название заметки, до 255 символов"`
	Markdown     string `json:"markdown,omitempty" jsonschema:"содержимое заметки в Markdown, необязательно"`
	ParentNoteID string `json:"parent_note_id,omitempty" jsonschema:"id родительской заметки из list_notes, если нужна подзаметка"`
}

type addBlocksArgs struct {
	NoteID       string `json:"note_id" jsonschema:"id заметки из list_notes"`
	Markdown     string `json:"markdown" jsonschema:"текст новых блоков в Markdown"`
	AfterBlockID string `json:"after_block_id,omitempty" jsonschema:"id блока из get_note, после которого вставить; если не указан — в конец заметки"`
}

func createNote(uc notes.Usecase) mcp.ToolHandlerFor[createNoteArgs, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, args createNoteArgs) (*mcp.CallToolResult, any, error) {
		userID, err := userIDFromRequest(req)
		if err != nil {
			return nil, nil, err
		}

		request := notes.CreateNoteRequest{Title: args.Title}
		if args.ParentNoteID != "" {
			parentID, err := uuid.FromString(args.ParentNoteID)
			if err != nil {
				return nil, nil, errInvalidParentID
			}
			request.ParentNoteID = &parentID
		}

		var warnings []string
		if args.Markdown != "" {
			request.InitialBlocks, warnings, err = markdownToBlocks(args.Markdown)
			if err != nil {
				return nil, nil, err
			}
		}

		note, err := uc.CreateNote(ctx, userID, request)
		if err != nil {
			return nil, nil, toolError(ctx, err)
		}

		text := "Готово: заметка создана (id: " + note.ID.String() + ")" + formatWarnings(warnings)
		return textResult(text), nil, nil
	}
}

func addBlocks(uc notes.Usecase) mcp.ToolHandlerFor[addBlocksArgs, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, args addBlocksArgs) (*mcp.CallToolResult, any, error) {
		userID, err := userIDFromRequest(req)
		if err != nil {
			return nil, nil, err
		}

		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return nil, nil, errInvalidNoteID
		}

		var afterID *uuid.UUID
		if args.AfterBlockID != "" {
			id, err := uuid.FromString(args.AfterBlockID)
			if err != nil {
				return nil, nil, errInvalidAfterBlockID
			}
			afterID = &id
		}

		blocks, warnings, err := markdownToBlocks(args.Markdown)
		if err != nil {
			return nil, nil, err
		}

		// Если заметку в этот момент правят в браузере, перечитываем её и пробуем ещё раз.
		err = insertBlocks(ctx, uc, userID, noteID, afterID, blocks)
		if errors.Is(err, models.ErrNoteConflict) {
			err = insertBlocks(ctx, uc, userID, noteID, afterID, blocks)
		}
		if err != nil {
			return nil, nil, toolError(ctx, err)
		}

		text := "Готово: добавлено блоков: " + strconv.Itoa(len(blocks)) + formatWarnings(warnings)
		return textResult(text), nil, nil
	}
}

// insertBlocks вставляет блоки цепочкой: каждый следующий после предыдущего.
func insertBlocks(ctx context.Context, uc notes.Usecase, userID, noteID uuid.UUID, afterID *uuid.UUID, blocks [][]byte) error {
	note, err := uc.GetNote(ctx, userID, noteID)
	if err != nil {
		return err
	}

	// Без after_block_id операция вставила бы блок в начало, поэтому берём последний блок.
	prev := afterID
	if prev == nil && len(note.Blocks) > 0 {
		prev = &note.Blocks[len(note.Blocks)-1].ID
	}
	if afterID != nil && !lo.ContainsBy(note.Blocks, func(b models.Block) bool { return b.ID == *afterID }) {
		return models.ErrBlockNotFound
	}

	ops := make([]notes.NoteOperation, 0, len(blocks))
	for _, content := range blocks {
		id := uuid.NewV4()
		ops = append(ops, notes.NoteOperation{
			Type:         opInsertBlock,
			BlockID:      id,
			Content:      content,
			AfterBlockID: prev,
		})
		prev = &id
	}

	_, err = uc.ApplyOperations(ctx, userID, noteID, notes.ApplyOperationsRequest{
		BaseVersion:          note.Version,
		RequestID:            uuid.NewV4(),
		ExpectedOrderVersion: &note.OrderVersion,
		Operations:           ops,
	})
	return err
}

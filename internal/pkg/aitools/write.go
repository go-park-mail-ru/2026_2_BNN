package aitools

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

const (
	opInsertBlock  = "insert_block"
	subnoteType    = "subnote"
	addBlockWindow = 10 * time.Minute
	alreadyAdded   = "Эти блоки уже добавлены таким же вызовом за последние минуты, повторно не добавляю"
)

var (
	errInvalidParentID     = errors.New("parent_note_id должен быть id заметки из list_notes")
	errInvalidAfterBlockID = errors.New("after_block_id должен быть id блока из get_note, он указан в конце строки как (block: id)")
)

type createNoteArgs struct {
	Title        string `json:"title" jsonschema:"название заметки, до 255 символов"`
	Markdown     string `json:"markdown,omitempty" jsonschema:"содержимое заметки в Markdown, необязательно"`
	ParentNoteID string `json:"parent_note_id,omitempty" jsonschema:"id родительской заметки из list_notes, если нужна подзаметка"`
}

type subnoteCard struct {
	Type        string `json:"type"`
	Text        string `json:"text"`
	ChildNoteID string `json:"childNoteId"`
}

type addBlocksArgs struct {
	NoteID       string `json:"note_id" jsonschema:"id заметки из list_notes"`
	Markdown     string `json:"markdown" jsonschema:"текст новых блоков в Markdown"`
	AfterBlockID string `json:"after_block_id,omitempty" jsonschema:"id блока из get_note, после которого вставить; если не указан — в конец заметки"`
}

func createNote(uc notes.Usecase) runFunc[createNoteArgs] {
	return func(ctx context.Context, userID uuid.UUID, args createNoteArgs) (string, error) {
		request := notes.CreateNoteRequest{Title: args.Title}
		if args.ParentNoteID != "" {
			parentID, err := uuid.FromString(args.ParentNoteID)
			if err != nil {
				return "", errInvalidParentID
			}
			request.ParentNoteID = &parentID
		}

		var warnings []string
		if args.Markdown != "" {
			var err error
			request.InitialBlocks, warnings, err = markdownToBlocks(args.Markdown)
			if err != nil {
				return "", err
			}
		}

		note, err := uc.CreateNote(ctx, userID, request)
		if err != nil {
			return "", toolError(ctx, err)
		}

		if request.ParentNoteID != nil {
			if err := addSubnoteCard(ctx, uc, userID, *request.ParentNoteID, note.ID); err != nil {
				if delErr := uc.DeleteNote(ctx, userID, note.ID); delErr != nil {
					slog.ErrorContext(ctx, "AI subnote rollback failed", "error", delErr)
				}
				return "", toolError(ctx, err)
			}
		}

		text := "Готово: заметка создана (id: " + note.ID.String() + ")" + formatWarnings(warnings)
		return text, nil
	}
}

func addSubnoteCard(ctx context.Context, uc notes.Usecase, userID, parentID, childID uuid.UUID) error {
	card, err := json.Marshal(subnoteCard{Type: subnoteType, ChildNoteID: childID.String()})
	if err != nil {
		return err
	}

	requestID := uuid.NewV5(childID, subnoteType)
	err = insertBlocks(ctx, uc, userID, parentID, nil, [][]byte{card}, requestID)
	if errors.Is(err, models.ErrNoteConflict) {
		err = insertBlocks(ctx, uc, userID, parentID, nil, [][]byte{card}, requestID)
	}
	return err
}

func addBlocks(uc notes.Usecase) runFunc[addBlocksArgs] {
	return func(ctx context.Context, userID uuid.UUID, args addBlocksArgs) (string, error) {
		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return "", errInvalidNoteID
		}

		var afterID *uuid.UUID
		if args.AfterBlockID != "" {
			id, err := uuid.FromString(args.AfterBlockID)
			if err != nil {
				return "", errInvalidAfterBlockID
			}
			afterID = &id
		}

		blocks, warnings, err := markdownToBlocks(args.Markdown)
		if err != nil {
			return "", err
		}

		requestID := addBlocksRequestID(userID, noteID, args, time.Now())
		err = insertBlocks(ctx, uc, userID, noteID, afterID, blocks, requestID)
		if errors.Is(err, models.ErrNoteConflict) && !requestReused(err) {
			err = insertBlocks(ctx, uc, userID, noteID, afterID, blocks, requestID)
		}
		if requestReused(err) {
			return alreadyAdded, nil
		}
		if err != nil {
			return "", toolError(ctx, err)
		}

		text := "Готово: добавлено блоков: " + strconv.Itoa(len(blocks)) + formatWarnings(warnings)
		return text, nil
	}
}

func addBlocksRequestID(userID, noteID uuid.UUID, args addBlocksArgs, now time.Time) uuid.UUID {
	window := strconv.FormatInt(now.Unix()/int64(addBlockWindow/time.Second), 10)
	name := strings.Join([]string{userID.String(), noteID.String(), args.AfterBlockID, window, args.Markdown}, "\n")
	return uuid.NewV5(uuid.NamespaceOID, name)
}

func requestReused(err error) bool {
	var conflict *models.NoteOperationConflict
	return errors.As(err, &conflict) && conflict.Code == notes.ConflictRequestReused
}

func insertBlocks(ctx context.Context, uc notes.Usecase, userID, noteID uuid.UUID, afterID *uuid.UUID, blocks [][]byte, requestID uuid.UUID) error {
	note, err := uc.GetNote(ctx, userID, noteID)
	if err != nil {
		return err
	}

	prev := afterID
	if prev == nil && len(note.Blocks) > 0 {
		prev = &note.Blocks[len(note.Blocks)-1].ID
	}
	if afterID != nil && !lo.ContainsBy(note.Blocks, func(b models.Block) bool { return b.ID == *afterID }) {
		return models.ErrBlockNotFound
	}

	ops := make([]notes.NoteOperation, 0, len(blocks))
	for i, content := range blocks {
		id := uuid.NewV5(requestID, strconv.Itoa(i))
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
		RequestID:            requestID,
		ExpectedOrderVersion: &note.OrderVersion,
		Operations:           ops,
	})
	return err
}

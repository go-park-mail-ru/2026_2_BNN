package aitools

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

const (
	defaultNotesLimit = 20
	maxNotesLimit     = 100

	maxChecklistItems = 50

	checkedKey = "checked"

	itemChecked   = "отмечен как сделанный"
	itemUnchecked = "отметка снята"
	noFavorites   = "Избранных заметок нет"
)

var (
	errInvalidPage  = errors.New("limit должен быть от 1 до 100, offset не меньше 0")
	errInvalidItems = errors.New("items должен содержать от 1 до 50 пунктов")
	errNotChecklist = errors.New("этот блок не пункт чек-листа, отмечать можно только пункты - [ ]")
)

type listNotesArgs struct {
	Limit  int64  `json:"limit,omitempty" jsonschema:"сколько заметок вернуть, от 1 до 100, по умолчанию 20"`
	Offset int64  `json:"offset,omitempty" jsonschema:"сколько заметок пропустить с начала списка, по умолчанию 0"`
	Tag    string `json:"tag,omitempty" jsonschema:"название тега: вернуть только заметки с этим тегом"`
}

type getNoteArgs struct {
	NoteID string `json:"note_id" jsonschema:"id заметки из list_notes"`
}

type checklistItem struct {
	BlockID string `json:"block_id" jsonschema:"id пункта чек-листа из get_note, указан в конце строки как (block: id)"`
	Checked bool   `json:"checked" jsonschema:"true — отметить как сделанное, false — снять отметку"`
}

type setChecklistItemsArgs struct {
	NoteID string          `json:"note_id" jsonschema:"id заметки"`
	Items  []checklistItem `json:"items" jsonschema:"пункты чек-листа этой заметки, от 1 до 50"`
}

func listNotes(uc notes.Usecase) runFunc[listNotesArgs] {
	return func(ctx context.Context, userID uuid.UUID, args listNotesArgs) (string, error) {
		limit := lo.CoalesceOrEmpty(args.Limit, defaultNotesLimit)
		if limit < 1 || limit > maxNotesLimit || args.Offset < 0 {
			return "", errInvalidPage
		}

		if args.Tag != "" {
			list, err := uc.GetNotesByTag(ctx, userID, args.Tag, limit, args.Offset)
			if err != nil {
				return "", toolError(ctx, err)
			}
			return formatNotes(list), nil
		}

		list, err := uc.GetNotes(ctx, userID, limit, args.Offset)
		if err != nil {
			return "", toolError(ctx, err)
		}

		return formatNoteTree(list), nil
	}
}

func getNote(uc notes.Usecase) runFunc[getNoteArgs] {
	return func(ctx context.Context, userID uuid.UUID, args getNoteArgs) (string, error) {
		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return "", errInvalidNoteID
		}

		note, err := uc.GetNote(ctx, userID, noteID)
		if err != nil {
			return "", toolError(ctx, err)
		}

		children, err := uc.GetChildNotes(ctx, userID, noteID)
		if err != nil {
			return "", toolError(ctx, err)
		}

		return formatNote(note, children), nil
	}
}

func setChecklistItems(uc notes.Usecase) runFunc[setChecklistItemsArgs] {
	return func(ctx context.Context, userID uuid.UUID, args setChecklistItemsArgs) (string, error) {
		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return "", errInvalidNoteID
		}

		if len(args.Items) == 0 || len(args.Items) > maxChecklistItems {
			return "", errInvalidItems
		}

		items := lo.UniqBy(args.Items, func(item checklistItem) string { return item.BlockID })
		blockIDs := make([]uuid.UUID, 0, len(items))
		for _, item := range items {
			blockID, err := uuid.FromString(item.BlockID)
			if err != nil {
				return "", errInvalidBlockID
			}
			blockIDs = append(blockIDs, blockID)
		}

		result, err := checkItems(ctx, uc, userID, noteID, items, blockIDs)
		if errors.Is(err, models.ErrNoteConflict) {
			result, err = checkItems(ctx, uc, userID, noteID, items, blockIDs)
		}
		if err != nil {
			return "", toolError(ctx, err)
		}
		if result.done == 0 {
			return "", result.lastErr
		}

		text := "Готово: изменено пунктов: " + strconv.Itoa(result.done) + " из " + strconv.Itoa(len(items)) + "\n" + result.lines
		return text, nil
	}
}

type checklistResult struct {
	lines   string
	done    int
	lastErr error
}

func checkItems(ctx context.Context, uc notes.Usecase, userID, noteID uuid.UUID, items []checklistItem, blockIDs []uuid.UUID) (checklistResult, error) {
	note, err := uc.GetNote(ctx, userID, noteID)
	if err != nil {
		return checklistResult{}, err
	}

	var result checklistResult
	var b strings.Builder
	ops := make([]notes.NoteOperation, 0, len(items))
	for i, item := range items {
		op, err := checklistOperation(note.Blocks, blockIDs[i], item.Checked)
		if err != nil {
			result.lastErr = err
			b.WriteString("- " + item.BlockID + ": ошибка — " + err.Error() + "\n")
			continue
		}

		ops = append(ops, op)
		b.WriteString("- " + item.BlockID + ": " + lo.Ternary(item.Checked, itemChecked, itemUnchecked) + "\n")
	}

	if len(ops) == 0 {
		return result, nil
	}

	_, err = uc.ApplyOperations(ctx, userID, noteID, notes.ApplyOperationsRequest{
		BaseVersion: note.Version,
		RequestID:   uuid.NewV4(),
		Operations:  ops,
	})
	if err != nil {
		return checklistResult{}, err
	}

	result.lines = b.String()
	result.done = len(ops)
	return result, nil
}

func checklistOperation(blocks []models.Block, blockID uuid.UUID, checked bool) (notes.NoteOperation, error) {
	block, ok := lo.Find(blocks, func(b models.Block) bool { return b.ID == blockID })
	if !ok {
		return notes.NoteOperation{}, errBlockNotFound
	}

	var content map[string]json.RawMessage
	if err := json.Unmarshal(block.Content, &content); err != nil {
		return notes.NoteOperation{}, errNotChecklist
	}

	var blockType string
	if err := json.Unmarshal(content[typeKey], &blockType); err != nil || blockType != blockChecklist {
		return notes.NoteOperation{}, errNotChecklist
	}

	content[checkedKey] = lo.Ternary(checked, json.RawMessage("true"), json.RawMessage("false"))
	newContent, err := json.Marshal(content)
	if err != nil {
		return notes.NoteOperation{}, errInternal
	}

	return notes.NoteOperation{
		Type:                 opUpdateBlock,
		BlockID:              block.ID,
		ExpectedBlockVersion: &block.Version,
		Content:              newContent,
	}, nil
}

func listFavorites(uc notes.Usecase) runFunc[struct{}] {
	return func(ctx context.Context, userID uuid.UUID, _ struct{}) (string, error) {
		list, err := uc.GetFavorites(ctx, userID)
		if err != nil {
			return "", toolError(ctx, err)
		}
		if len(list) == 0 {
			return noFavorites, nil
		}

		return formatNotes(list), nil
	}
}

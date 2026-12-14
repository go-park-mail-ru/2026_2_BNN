package aitools

import (
	"context"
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

	itemChecked   = "отмечен как сделанный"
	itemUnchecked = "отметка снята"
	noFavorites   = "Избранных заметок нет"
)

var (
	errInvalidPage  = errors.New("limit должен быть от 1 до 100, offset не меньше 0")
	errInvalidItems = errors.New("items должен содержать от 1 до 50 пунктов")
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

		blockIDs := make([]uuid.UUID, 0, len(args.Items))
		for _, item := range args.Items {
			blockID, err := uuid.FromString(item.BlockID)
			if err != nil {
				return "", errInvalidBlockID
			}
			blockIDs = append(blockIDs, blockID)
		}

		var b strings.Builder
		done := 0
		var lastErr error
		for i, item := range args.Items {
			err := uc.SetChecklistItem(ctx, userID, noteID, blockIDs[i], item.Checked)
			if errors.Is(err, models.ErrNoteNotFound) || errors.Is(err, models.ErrForbidden) {
				return "", toolError(ctx, err)
			}
			if err != nil {
				lastErr = toolError(ctx, err)
				b.WriteString("- " + item.BlockID + ": ошибка — " + lastErr.Error() + "\n")
				continue
			}

			done++
			b.WriteString("- " + item.BlockID + ": " + lo.Ternary(item.Checked, itemChecked, itemUnchecked) + "\n")
		}

		if done == 0 {
			return "", lastErr
		}

		text := "Готово: изменено пунктов: " + strconv.Itoa(done) + " из " + strconv.Itoa(len(args.Items)) + "\n" + b.String()
		return text, nil
	}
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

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
	defaultSearchLimit = 20
	maxSearchLimit     = 50
	defaultTasksLimit  = 100
	maxTasksLimit      = 200

	nothingFound = "Ничего не найдено"
	noOpenTasks  = "Невыполненных пунктов нет"
)

var (
	errInvalidQuery      = errors.New("query — слово или фраза для поиска, до 100 символов")
	errInvalidSearchPage = errors.New("limit должен быть от 1 до 50")
	errInvalidTasksLimit = errors.New("limit должен быть от 1 до 200")
)

type searchNotesArgs struct {
	Query string `json:"query" jsonschema:"слово или фраза для поиска, без учёта регистра"`
	Limit int64  `json:"limit,omitempty" jsonschema:"сколько заметок вернуть, от 1 до 50, по умолчанию 20"`
}

type listOpenTasksArgs struct {
	NoteID string `json:"note_id,omitempty" jsonschema:"id заметки, если нужны пункты только из неё"`
	Limit  int64  `json:"limit,omitempty" jsonschema:"сколько пунктов вернуть, от 1 до 200, по умолчанию 100"`
}

func searchNotes(uc notes.Usecase) runFunc[searchNotesArgs] {
	return func(ctx context.Context, userID uuid.UUID, args searchNotesArgs) (string, error) {
		limit := lo.CoalesceOrEmpty(args.Limit, defaultSearchLimit)
		if limit < 1 || limit > maxSearchLimit {
			return "", errInvalidSearchPage
		}

		found, err := uc.SearchNotes(ctx, userID, args.Query, limit)
		if errors.Is(err, models.ErrValidation) {
			return "", errInvalidQuery
		}
		if err != nil {
			return "", toolError(ctx, err)
		}

		return formatSearch(found), nil
	}
}

func listOpenTasks(uc notes.Usecase) runFunc[listOpenTasksArgs] {
	return func(ctx context.Context, userID uuid.UUID, args listOpenTasksArgs) (string, error) {
		var noteID *uuid.UUID
		if args.NoteID != "" {
			id, err := uuid.FromString(args.NoteID)
			if err != nil {
				return "", errInvalidNoteID
			}
			noteID = &id
		}

		limit := lo.CoalesceOrEmpty(args.Limit, defaultTasksLimit)
		if limit < 1 || limit > maxTasksLimit {
			return "", errInvalidTasksLimit
		}

		list, err := uc.GetOpenTasks(ctx, userID, noteID, limit)
		if err != nil {
			return "", toolError(ctx, err)
		}

		return formatOpenTasks(list, limit), nil
	}
}

func formatSearch(found []models.Note) string {
	if len(found) == 0 {
		return nothingFound
	}

	var b strings.Builder
	for _, n := range found {
		b.WriteString("- " + noteLine(n, true) + "\n")
		for _, block := range n.Blocks {
			content, ok := parseBlock(block)
			if !ok {
				continue
			}
			b.WriteString(treeIndent + "> " + snippet(content.Text) + blockSuffix(block) + "\n")
		}
	}

	return b.String()
}

func formatOpenTasks(list []models.Note, limit int64) string {
	if len(list) == 0 {
		return noOpenTasks
	}

	var b strings.Builder
	var count int64
	for i, n := range list {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString("## " + lo.CoalesceOrEmpty(n.Title, untitled) + " (id: " + n.ID.String() + ")\n")
		for _, block := range n.Blocks {
			content, ok := parseBlock(block)
			if !ok {
				continue
			}
			count++
			b.WriteString(formatBlock(content, 0) + blockSuffix(block) + "\n")
		}
	}

	if count >= limit {
		b.WriteString("\nПоказано пунктов: " + strconv.FormatInt(count, 10) + " — это лимит, могут быть ещё: укажи note_id или увеличь limit\n")
	}

	return b.String()
}

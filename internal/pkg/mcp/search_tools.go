package mcp

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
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

func registerSearchTools(server *mcp.Server, uc notes.Usecase) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "search_notes",
		Description: "Ищет слово или фразу в названиях и тексте заметок, доступных пользователю, без учёта регистра. " +
			"Для каждой найденной заметки — название, id, роль и до трёх совпавших блоков с их id. " +
			"Вызывай, когда пользователь спрашивает, где он что-то записал, или ищет заметку по содержимому.",
		Annotations: readOnlyTool(),
	}, searchNotes(uc))

	mcp.AddTool(server, &mcp.Tool{
		Name: "list_open_tasks",
		Description: "Невыполненные пункты чек-листов по всем заметкам пользователя или по одной (note_id), сгруппированные по заметкам, " +
			"с id заметки и id каждого пункта. Вызывай, когда пользователь спрашивает, что ему осталось сделать; " +
			"отметить пункты можно через set_checklist_items.",
		Annotations: readOnlyTool(),
	}, listOpenTasks(uc))
}

func searchNotes(uc notes.Usecase) mcp.ToolHandlerFor[searchNotesArgs, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, args searchNotesArgs) (*mcp.CallToolResult, any, error) {
		userID, err := userIDFromRequest(req)
		if err != nil {
			return nil, nil, err
		}

		limit := lo.CoalesceOrEmpty(args.Limit, defaultSearchLimit)
		if limit < 1 || limit > maxSearchLimit {
			return nil, nil, errInvalidSearchPage
		}

		found, err := uc.SearchNotes(ctx, userID, args.Query, limit)
		if errors.Is(err, models.ErrValidation) {
			return nil, nil, errInvalidQuery
		}
		if err != nil {
			return nil, nil, toolError(ctx, err)
		}

		return textResult(formatSearch(found)), nil, nil
	}
}

func listOpenTasks(uc notes.Usecase) mcp.ToolHandlerFor[listOpenTasksArgs, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, args listOpenTasksArgs) (*mcp.CallToolResult, any, error) {
		userID, err := userIDFromRequest(req)
		if err != nil {
			return nil, nil, err
		}

		var noteID *uuid.UUID
		if args.NoteID != "" {
			id, err := uuid.FromString(args.NoteID)
			if err != nil {
				return nil, nil, errInvalidNoteID
			}
			noteID = &id
		}

		limit := lo.CoalesceOrEmpty(args.Limit, defaultTasksLimit)
		if limit < 1 || limit > maxTasksLimit {
			return nil, nil, errInvalidTasksLimit
		}

		list, err := uc.GetOpenTasks(ctx, userID, noteID, limit)
		if err != nil {
			return nil, nil, toolError(ctx, err)
		}

		return textResult(formatOpenTasks(list, limit)), nil, nil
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

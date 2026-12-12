package mcp

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

const (
	defaultNotesLimit = 20
	maxNotesLimit     = 100

	maxResultRunes = 30000
	resultCut      = "\n…ответ обрезан, уточни запрос"

	maxChecklistItems = 50

	itemChecked   = "отмечен как сделанный"
	itemUnchecked = "отметка снята"
	noFavorites   = "Избранных заметок нет"
)

var (
	errUnauthenticated = errors.New("пользователь не аутентифицирован")
	errInvalidArgs     = errors.New("неверные параметры, проверь аргументы вызова")
	errInvalidPage     = errors.New("limit должен быть от 1 до 100, offset не меньше 0")
	errInvalidNoteID   = errors.New("note_id должен быть id заметки из list_notes")
	errInvalidBlockID  = errors.New("block_id должен быть id блока из get_note, он указан в конце строки как (block: id)")
	errNoteNotFound    = errors.New("заметка не найдена или к ней нет доступа, найди нужную через list_notes")
	errBlockNotFound   = errors.New("блок не найден в этой заметке, перечитай её через get_note")
	errForbidden       = errors.New("нет прав на это действие: у пользователя доступ к заметке только на чтение")
	errConflict        = errors.New("заметку только что изменили, перечитай её через get_note и повтори")
	errInvalidItems    = errors.New("items должен содержать от 1 до 50 пунктов")
	errInternal        = errors.New("внутренняя ошибка, попробуйте позже")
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

func registerNoteTools(server *mcp.Server, uc notes.Usecase) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "list_notes",
		Description: "Список заметок пользователя деревом: свои и те, куда его пригласили; подзаметки — с отступом под родителем. " +
			"Для каждой — название, id, роль пользователя (владелец, редактор или читатель) и дата изменения, сначала самые свежие. " +
			"С параметром tag — только заметки с этим тегом, плоским списком. " +
			"Вызывай, чтобы найти заметку по названию или узнать её id, а потом прочитай её через get_note; для поиска по тексту есть search_notes.",
		Annotations: readOnlyTool(),
	}, listNotes(uc))

	mcp.AddTool(server, &mcp.Tool{
		Name: "get_note",
		Description: "Содержимое заметки в Markdown: название, роль пользователя, теги, блоки по порядку и список подзаметок с id. " +
			"В конце каждого блока указан его id: (block: id). Пункты чек-листа показаны как - [ ] (не сделано) и - [x] (сделано). " +
			"Вызывай, чтобы ответить по содержимому заметки или узнать id блока перед изменением.",
		Annotations: readOnlyTool(),
	}, getNote(uc))

	mcp.AddTool(server, &mcp.Tool{
		Name: "list_favorites",
		Description: "Избранные заметки пользователя: название, id и дата изменения. " +
			"Вызывай, когда пользователь спрашивает про избранное или важные для него заметки.",
		Annotations: readOnlyTool(),
	}, listFavorites(uc))

	mcp.AddTool(server, &mcp.Tool{
		Name: "list_notifications",
		Description: "Уведомления пользователя, сначала новые: кто изменил или удалил общие заметки. " +
			"Непрочитанные помечены [новое]. Вызывай, когда пользователь спрашивает, что нового или что изменилось.",
		Annotations: readOnlyTool(),
	}, listNotifications(uc))

	mcp.AddTool(server, &mcp.Tool{
		Name: "set_checklist_items",
		Description: "Отмечает пункты чек-листа как сделанные (checked=true) или снимает отметку (checked=false), до 50 пунктов одной заметки за вызов. " +
			"Меняет только эти пункты, остальное содержимое заметки не трогает. " +
			"Вызывай, когда пользователь попросил отметить пункты; id пунктов бери из get_note.",
		Annotations: writeTool(true),
	}, setChecklistItems(uc))

	mcp.AddTool(server, &mcp.Tool{
		Name: "create_note",
		Description: "Создаёт новую заметку с названием и, если нужно, сразу с содержимым в Markdown (формат такой же, как у add_blocks). " +
			"Чтобы создать подзаметку, передай parent_note_id — id родительской заметки из list_notes. " +
			"Вызывай, когда пользователь просит создать заметку или подзаметку.",
		Annotations: writeTool(false),
	}, createNote(uc))

	mcp.AddTool(server, &mcp.Tool{
		Name: "add_blocks",
		Description: "Дописывает в заметку новые блоки из текста в Markdown. Поддерживаются: # и ## — заголовок, ### — подзаголовок, " +
			"обычные абзацы, списки - и 1., чек-листы - [ ] и - [x], цитаты >, **жирный**, *курсив*, ~~зачёркнутый~~. " +
			"Разделяй абзацы и блоки пустой строкой. За один вызов — до 100 блоков. " +
			"По умолчанию добавляет в конец заметки; чтобы вставить в середину, передай after_block_id из get_note. " +
			"Существующие блоки не меняет. Вызывай, когда пользователь просит дописать что-то в заметку, например добавить задачи.",
		Annotations: writeTool(false),
	}, addBlocks(uc))

	mcp.AddTool(server, &mcp.Tool{
		Name: "update_block",
		Description: "Заменяет текст одного блока заметки. Тип блока и отметка пункта чек-листа не меняются. " +
			"Текст — одна строка или абзац в Markdown: **жирный**, *курсив*, ~~зачёркнутый~~; без пустых строк. " +
			"Старый текст пропадает, поэтому сначала покажи пользователю, что именно заменишь. " +
			"Вызывай, когда пользователь просит исправить или переписать конкретный блок; id блока бери из get_note.",
		Annotations: editTool(),
	}, updateBlock(uc))

	registerSearchTools(server, uc)
	registerNoteTagTools(server, uc)
}

func readOnlyTool() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: lo.ToPtr(false)}
}

func writeTool(idempotent bool) *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		DestructiveHint: lo.ToPtr(false),
		IdempotentHint:  idempotent,
		OpenWorldHint:   lo.ToPtr(false),
	}
}

// editTool — для инструментов, которые перезаписывают данные пользователя.
func editTool() *mcp.ToolAnnotations {
	return &mcp.ToolAnnotations{
		DestructiveHint: lo.ToPtr(true),
		IdempotentHint:  true,
		OpenWorldHint:   lo.ToPtr(false),
	}
}

func listNotes(uc notes.Usecase) mcp.ToolHandlerFor[listNotesArgs, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, args listNotesArgs) (*mcp.CallToolResult, any, error) {
		userID, err := userIDFromRequest(req)
		if err != nil {
			return nil, nil, err
		}

		limit := lo.CoalesceOrEmpty(args.Limit, defaultNotesLimit)
		if limit < 1 || limit > maxNotesLimit || args.Offset < 0 {
			return nil, nil, errInvalidPage
		}

		if args.Tag != "" {
			list, err := uc.GetNotesByTag(ctx, userID, args.Tag, limit, args.Offset)
			if err != nil {
				return nil, nil, toolError(ctx, err)
			}
			return textResult(formatNotes(list)), nil, nil
		}

		list, err := uc.GetNotes(ctx, userID, limit, args.Offset)
		if err != nil {
			return nil, nil, toolError(ctx, err)
		}

		return textResult(formatNoteTree(list)), nil, nil
	}
}

func getNote(uc notes.Usecase) mcp.ToolHandlerFor[getNoteArgs, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, args getNoteArgs) (*mcp.CallToolResult, any, error) {
		userID, err := userIDFromRequest(req)
		if err != nil {
			return nil, nil, err
		}

		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return nil, nil, errInvalidNoteID
		}

		note, err := uc.GetNote(ctx, userID, noteID)
		if err != nil {
			return nil, nil, toolError(ctx, err)
		}

		children, err := uc.GetChildNotes(ctx, userID, noteID)
		if err != nil {
			return nil, nil, toolError(ctx, err)
		}

		return textResult(formatNote(note, children)), nil, nil
	}
}

func setChecklistItems(uc notes.Usecase) mcp.ToolHandlerFor[setChecklistItemsArgs, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, args setChecklistItemsArgs) (*mcp.CallToolResult, any, error) {
		userID, err := userIDFromRequest(req)
		if err != nil {
			return nil, nil, err
		}

		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return nil, nil, errInvalidNoteID
		}

		if len(args.Items) == 0 || len(args.Items) > maxChecklistItems {
			return nil, nil, errInvalidItems
		}

		// Сначала проверяем все id, чтобы не изменить половину пунктов и упасть на кривом id.
		blockIDs := make([]uuid.UUID, 0, len(args.Items))
		for _, item := range args.Items {
			blockID, err := uuid.FromString(item.BlockID)
			if err != nil {
				return nil, nil, errInvalidBlockID
			}
			blockIDs = append(blockIDs, blockID)
		}

		var b strings.Builder
		done := 0
		var lastErr error
		for i, item := range args.Items {
			err := uc.SetChecklistItem(ctx, userID, noteID, blockIDs[i], item.Checked)
			// Нет заметки или прав — дальше пробовать бессмысленно.
			if errors.Is(err, models.ErrNoteNotFound) || errors.Is(err, models.ErrForbidden) {
				return nil, nil, toolError(ctx, err)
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
			return nil, nil, lastErr
		}

		text := "Готово: изменено пунктов: " + strconv.Itoa(done) + " из " + strconv.Itoa(len(args.Items)) + "\n" + b.String()
		return textResult(text), nil, nil
	}
}

func listFavorites(uc notes.Usecase) mcp.ToolHandlerFor[struct{}, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		userID, err := userIDFromRequest(req)
		if err != nil {
			return nil, nil, err
		}

		list, err := uc.GetFavorites(ctx, userID)
		if err != nil {
			return nil, nil, toolError(ctx, err)
		}
		if len(list) == 0 {
			return textResult(noFavorites), nil, nil
		}

		return textResult(formatNotes(list)), nil, nil
	}
}

func userIDFromRequest(req *mcp.CallToolRequest) (uuid.UUID, error) {
	if req.Extra == nil || req.Extra.TokenInfo == nil {
		return uuid.Nil, errUnauthenticated
	}

	userID, err := uuid.FromString(req.Extra.TokenInfo.UserID)
	if err != nil {
		return uuid.Nil, errUnauthenticated
	}

	return userID, nil
}

func toolError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, models.ErrNoteNotFound):
		return errNoteNotFound
	case errors.Is(err, models.ErrBlockNotFound):
		return errBlockNotFound
	case errors.Is(err, models.ErrForbidden):
		return errForbidden
	case errors.Is(err, models.ErrNoteConflict):
		return errConflict
	case errors.Is(err, models.ErrTagExists):
		return errTagExists
	case errors.Is(err, models.ErrTagNotFound):
		return errTagNotFound
	case errors.Is(err, models.ErrValidation):
		return errInvalidArgs
	default:
		slog.ErrorContext(ctx, "MCP tool failed", "error", err)
		return errInternal
	}
}

func textResult(text string) *mcp.CallToolResult {
	if runes := []rune(text); len(runes) > maxResultRunes {
		text = string(runes[:maxResultRunes]) + resultCut
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}
}

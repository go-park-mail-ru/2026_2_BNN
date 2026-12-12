package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"bnn/internal/pkg/notes"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	uuid "github.com/satori/go.uuid"
)

var errTagNotFound = errors.New("тег не найден: посмотри теги через list_tags или создай через create_tag; " +
	"у общей заметки используются теги её владельца")

type noteTagArgs struct {
	NoteID string `json:"note_id" jsonschema:"id заметки"`
	Tag    string `json:"tag" jsonschema:"название тега из list_tags"`
}

func registerNoteTagTools(server *mcp.Server, uc notes.Usecase) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "add_note_tag",
		Description: "Вешает тег на заметку по названию тега. Тег должен уже существовать: смотри list_tags, при необходимости создай через create_tag. " +
			"Если тег уже висит на заметке, ничего не меняет. Вызывай, когда пользователь просит пометить заметку тегом.",
		Annotations: writeTool(true),
	}, changeNoteTag(uc.AddNoteTag, "Готово: тег «%s» на заметке"))

	mcp.AddTool(server, &mcp.Tool{
		Name: "remove_note_tag",
		Description: "Снимает тег с заметки. Сам тег не удаляется и остаётся на других заметках. " +
			"Вызывай, когда пользователь просит убрать тег с заметки.",
		Annotations: writeTool(true),
	}, changeNoteTag(uc.RemoveNoteTag, "Готово: тега «%s» на заметке нет"))
}

type noteTagChange func(ctx context.Context, userID, noteID uuid.UUID, tag string) error

func changeNoteTag(change noteTagChange, done string) mcp.ToolHandlerFor[noteTagArgs, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, args noteTagArgs) (*mcp.CallToolResult, any, error) {
		userID, err := userIDFromRequest(req)
		if err != nil {
			return nil, nil, err
		}

		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return nil, nil, errInvalidNoteID
		}

		if err := change(ctx, userID, noteID, args.Tag); err != nil {
			return nil, nil, toolError(ctx, err)
		}

		return textResult(fmt.Sprintf(done, strings.TrimSpace(args.Tag))), nil, nil
	}
}

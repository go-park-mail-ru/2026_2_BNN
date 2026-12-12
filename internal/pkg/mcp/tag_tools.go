package mcp

import (
	"context"
	"errors"
	"strings"

	"bnn/internal/models"
	"bnn/internal/pkg/tags"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/samber/lo"
)

const (
	defaultTagColor  = "#73B0FFFF"
	shortColorLength = len("#RRGGBB")
	opaqueAlpha      = "FF"

	noTags = "Тегов нет"
)

var (
	errInvalidTag = errors.New("название тега — от 1 до 30 символов, цвет — в формате #RRGGBB или #RRGGBBAA")
	errTagExists  = errors.New("тег с таким названием уже есть, посмотри теги через list_tags")
)

type createTagArgs struct {
	Name  string `json:"name" jsonschema:"название тега, от 1 до 30 символов"`
	Color string `json:"color,omitempty" jsonschema:"цвет в формате #RRGGBB или #RRGGBBAA; если не указан — голубой"`
}

func registerTagTools(server *mcp.Server, uc tags.Usecase) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "list_tags",
		Description: "Список тегов пользователя: название и цвет. " +
			"Вызывай, чтобы узнать, какие теги уже есть, прежде чем создавать новый или вешать тег на заметку.",
		Annotations: readOnlyTool(),
	}, listTags(uc))

	mcp.AddTool(server, &mcp.Tool{
		Name: "create_tag",
		Description: "Создаёт новый тег пользователя. Цвет необязателен. " +
			"Сначала проверь через list_tags, что такого тега ещё нет. Вызывай, когда пользователь просит создать тег.",
		Annotations: writeTool(false),
	}, createTag(uc))
}

func listTags(uc tags.Usecase) mcp.ToolHandlerFor[struct{}, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		userID, err := userIDFromRequest(req)
		if err != nil {
			return nil, nil, err
		}

		list, err := uc.ListTags(ctx, userID)
		if err != nil {
			return nil, nil, toolError(ctx, err)
		}

		return textResult(formatTags(list)), nil, nil
	}
}

func createTag(uc tags.Usecase) mcp.ToolHandlerFor[createTagArgs, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, args createTagArgs) (*mcp.CallToolResult, any, error) {
		userID, err := userIDFromRequest(req)
		if err != nil {
			return nil, nil, err
		}

		// В базе цвет хранится с прозрачностью, а модели обычно пишут #RRGGBB.
		color := lo.CoalesceOrEmpty(args.Color, defaultTagColor)
		if len(color) == shortColorLength {
			color += opaqueAlpha
		}

		tag, err := uc.CreateTag(ctx, userID, args.Name, color)
		if errors.Is(err, models.ErrValidation) {
			return nil, nil, errInvalidTag
		}
		if err != nil {
			return nil, nil, toolError(ctx, err)
		}

		return textResult("Готово: тег «" + tag.Name + "» создан"), nil, nil
	}
}

func formatTags(list []models.Tag) string {
	if len(list) == 0 {
		return noTags
	}

	var b strings.Builder
	for _, t := range list {
		b.WriteString("- " + t.Name + " (цвет: " + t.Color + ")\n")
	}

	return b.String()
}

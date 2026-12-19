package aitools

import (
	"context"
	"errors"
	"strings"

	"bnn/internal/models"
	"bnn/internal/pkg/tags"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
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

func listTags(uc tags.Usecase) runFunc[struct{}] {
	return func(ctx context.Context, userID uuid.UUID, _ struct{}) (string, error) {
		list, err := uc.ListTags(ctx, userID)
		if err != nil {
			return "", toolError(ctx, err)
		}

		return formatTags(list), nil
	}
}

func createTag(uc tags.Usecase) runFunc[createTagArgs] {
	return func(ctx context.Context, userID uuid.UUID, args createTagArgs) (string, error) {
		color := lo.CoalesceOrEmpty(args.Color, defaultTagColor)
		if len(color) == shortColorLength {
			color += opaqueAlpha
		}

		tag, err := uc.CreateTag(ctx, userID, args.Name, color)
		if errors.Is(err, models.ErrValidation) {
			return "", errInvalidTag
		}
		if err != nil {
			return "", toolError(ctx, err)
		}

		return "Готово: тег «" + tag.Name + "» создан", nil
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

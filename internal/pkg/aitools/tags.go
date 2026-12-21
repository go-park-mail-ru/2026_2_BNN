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
	errInvalidTag      = errors.New("название тега — от 1 до 30 символов, цвет — в формате #RRGGBB или #RRGGBBAA")
	errTagExists       = errors.New("тег с таким названием уже есть, посмотри теги через list_tags")
	errNothingToChange = errors.New("укажи новое название или новый цвет тега")
)

type createTagArgs struct {
	Name  string `json:"name" jsonschema:"название тега, от 1 до 30 символов"`
	Color string `json:"color,omitempty" jsonschema:"цвет в формате #RRGGBB или #RRGGBBAA; если не указан — голубой"`
}

type updateTagArgs struct {
	Tag   string `json:"tag" jsonschema:"текущее название тега из list_tags"`
	Name  string `json:"name,omitempty" jsonschema:"новое название, от 1 до 30 символов; если не указано — прежнее"`
	Color string `json:"color,omitempty" jsonschema:"новый цвет в формате #RRGGBB или #RRGGBBAA; если не указан — прежний"`
}

type tagArgs struct {
	Tag string `json:"tag" jsonschema:"название тега из list_tags"`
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
		tag, err := uc.CreateTag(ctx, userID, args.Name, fullColor(lo.CoalesceOrEmpty(args.Color, defaultTagColor)))
		if errors.Is(err, models.ErrValidation) {
			return "", errInvalidTag
		}
		if err != nil {
			return "", toolError(ctx, err)
		}

		return "Готово: тег «" + tag.Name + "» создан", nil
	}
}

func updateTag(uc tags.Usecase) runFunc[updateTagArgs] {
	return func(ctx context.Context, userID uuid.UUID, args updateTagArgs) (string, error) {
		if strings.TrimSpace(args.Name) == "" && args.Color == "" {
			return "", errNothingToChange
		}

		tag, err := findTag(ctx, uc, userID, args.Tag)
		if err != nil {
			return "", err
		}

		name := lo.CoalesceOrEmpty(strings.TrimSpace(args.Name), tag.Name)
		updated, err := uc.UpdateTag(ctx, userID, tag.ID, name, fullColor(lo.CoalesceOrEmpty(args.Color, tag.Color)))
		if errors.Is(err, models.ErrValidation) {
			return "", errInvalidTag
		}
		if err != nil {
			return "", toolError(ctx, err)
		}

		return "Готово: тег «" + updated.Name + "» обновлён", nil
	}
}

func deleteTag(uc tags.Usecase) runFunc[tagArgs] {
	return func(ctx context.Context, userID uuid.UUID, args tagArgs) (string, error) {
		tag, err := findTag(ctx, uc, userID, args.Tag)
		if err != nil {
			return "", err
		}

		if err := uc.DeleteTag(ctx, userID, tag.ID); err != nil {
			return "", toolError(ctx, err)
		}

		return "Готово: тег «" + tag.Name + "» удалён", nil
	}
}

func findTag(ctx context.Context, uc tags.Usecase, userID uuid.UUID, name string) (models.Tag, error) {
	list, err := uc.ListTags(ctx, userID)
	if err != nil {
		return models.Tag{}, toolError(ctx, err)
	}

	tag, ok := lo.Find(list, func(t models.Tag) bool { return strings.EqualFold(t.Name, strings.TrimSpace(name)) })
	if !ok {
		return models.Tag{}, errTagNotFound
	}

	return tag, nil
}

func fullColor(color string) string {
	if len(color) == shortColorLength {
		return color + opaqueAlpha
	}

	return color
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

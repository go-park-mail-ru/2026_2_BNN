package aitools

import (
	"context"
	"errors"
	"strings"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

var (
	errUnknownIcon  = errors.New("такой иконки нет, выбери id из списка: " + presetList(notes.IconPresets))
	errUnknownCover = errors.New("такой шапки нет, выбери id из списка: " + presetList(notes.CoverPresets))
	errUnknownColor = errors.New("такого цвета нет, выбери из списка: " + colorList())
	errEmptyTitle   = errors.New("название не может быть пустым")
	errLongTitle    = errors.New("название слишком длинное, нужно до 255 символов")
)

type appearanceArgs struct {
	NoteID string `json:"note_id" jsonschema:"id заметки"`
	Preset string `json:"preset" jsonschema:"id из списка в описании инструмента"`
	Color  string `json:"color,omitempty" jsonschema:"цвет из списка в описании инструмента; если не указан — голубой"`
}

type renameNoteArgs struct {
	NoteID string `json:"note_id" jsonschema:"id заметки"`
	Title  string `json:"title" jsonschema:"новое название заметки, от 1 до 255 символов"`
}

type favoriteArgs struct {
	NoteID   string `json:"note_id" jsonschema:"id заметки"`
	Favorite bool   `json:"favorite" jsonschema:"true — добавить в избранное, false — убрать из избранного"`
}

type appearanceSet func(ctx context.Context, userID, noteID uuid.UUID, presetID, color string) (models.Note, error)

type appearanceReset func(ctx context.Context, userID, noteID uuid.UUID) (models.Note, error)

func setAppearance(set appearanceSet, presets []notes.Preset, errUnknown error, done string) runFunc[appearanceArgs] {
	return func(ctx context.Context, userID uuid.UUID, args appearanceArgs) (string, error) {
		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return "", errInvalidNoteID
		}

		preset, ok := findPreset(presets, args.Preset)
		if !ok {
			return "", errUnknown
		}

		color, ok := findPreset(notes.PaletteColors, lo.CoalesceOrEmpty(args.Color, notes.PaletteColors[0].ID))
		if !ok {
			return "", errUnknownColor
		}

		if _, err := set(ctx, userID, noteID, preset.ID, color.ID); err != nil {
			return "", toolError(ctx, err)
		}

		return done, nil
	}
}

func resetAppearance(reset appearanceReset, done string) runFunc[getNoteArgs] {
	return func(ctx context.Context, userID uuid.UUID, args getNoteArgs) (string, error) {
		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return "", errInvalidNoteID
		}

		if _, err := reset(ctx, userID, noteID); err != nil {
			return "", toolError(ctx, err)
		}

		return done, nil
	}
}

func renameNote(uc notes.Usecase) runFunc[renameNoteArgs] {
	return func(ctx context.Context, userID uuid.UUID, args renameNoteArgs) (string, error) {
		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return "", errInvalidNoteID
		}

		title := strings.TrimSpace(args.Title)
		if title == "" {
			return "", errEmptyTitle
		}

		err = replaceTitle(ctx, uc, userID, noteID, title)
		if errors.Is(err, models.ErrNoteConflict) {
			err = replaceTitle(ctx, uc, userID, noteID, title)
		}
		if errors.Is(err, models.ErrValidation) {
			return "", errLongTitle
		}
		if err != nil {
			return "", toolError(ctx, err)
		}

		return "Готово: заметка переименована в «" + title + "»", nil
	}
}

func replaceTitle(ctx context.Context, uc notes.Usecase, userID, noteID uuid.UUID, title string) error {
	note, err := uc.GetNote(ctx, userID, noteID)
	if err != nil {
		return err
	}

	_, err = uc.UpdateNote(ctx, userID, noteID, notes.UpdateNoteRequest{
		ExpectedVersion: note.Version,
		Title:           title,
		Blocks: lo.Map(note.Blocks, func(b models.Block, _ int) notes.BlockInput {
			return notes.BlockInput{ID: &b.ID, Content: b.Content}
		}),
	})
	return err
}

func setFavorite(uc notes.Usecase) runFunc[favoriteArgs] {
	return func(ctx context.Context, userID uuid.UUID, args favoriteArgs) (string, error) {
		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return "", errInvalidNoteID
		}

		change, done := uc.RemoveFavorite, "Готово: заметка убрана из избранного"
		if args.Favorite {
			change, done = uc.AddFavorite, "Готово: заметка в избранном"
		}

		if err := change(ctx, userID, noteID); err != nil {
			return "", toolError(ctx, err)
		}

		return done, nil
	}
}

func findPreset(list []notes.Preset, value string) (notes.Preset, bool) {
	value = strings.TrimSpace(value)
	return lo.Find(list, func(p notes.Preset) bool {
		return strings.EqualFold(p.ID, value) || strings.EqualFold(p.Label, value)
	})
}

func presetList(list []notes.Preset) string {
	return strings.Join(lo.Map(list, func(p notes.Preset, _ int) string { return p.ID + " (" + p.Label + ")" }), ", ")
}

func colorList() string {
	return strings.Join(lo.Map(notes.PaletteColors, func(p notes.Preset, _ int) string { return p.Label }), ", ")
}

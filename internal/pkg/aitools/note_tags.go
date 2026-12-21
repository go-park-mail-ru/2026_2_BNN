package aitools

import (
	"context"
	"errors"
	"fmt"
	"strings"

	uuid "github.com/satori/go.uuid"
)

var errTagNotFound = errors.New("тег не найден: посмотри теги через list_tags или создай через create_tag; " +
	"у общей заметки используются теги её владельца")

type noteTagArgs struct {
	NoteID string `json:"note_id" jsonschema:"id заметки"`
	Tag    string `json:"tag" jsonschema:"название тега из list_tags"`
}

type noteTagChange func(ctx context.Context, userID, noteID uuid.UUID, tag string) error

func changeNoteTag(change noteTagChange, done string) runFunc[noteTagArgs] {
	return func(ctx context.Context, userID uuid.UUID, args noteTagArgs) (string, error) {
		noteID, err := uuid.FromString(args.NoteID)
		if err != nil {
			return "", errInvalidNoteID
		}

		if err := change(ctx, userID, noteID, args.Tag); err != nil {
			return "", toolError(ctx, err)
		}

		return fmt.Sprintf(done, strings.TrimSpace(args.Tag)), nil
	}
}

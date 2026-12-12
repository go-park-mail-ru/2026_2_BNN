package notes

import (
	"testing"

	"bnn/internal/models"

	"github.com/stretchr/testify/assert"
)

func TestNoteIcon(t *testing.T) {
	tests := []struct {
		name     string
		note     models.Note
		expected *Icon
	}{
		{name: "no icon", note: models.Note{Icon: "📌"}},
		{
			name:     "image",
			note:     models.Note{IconImage: "/note-icons/a.webp"},
			expected: &Icon{Kind: "image", URL: "/note-icons/a.webp"},
		},
		{
			name:     "preset",
			note:     models.Note{IconPreset: "bookmark", IconColor: "#A98BF0FF"},
			expected: &Icon{Kind: "preset", ID: "bookmark", Background: "#A98BF0FF"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, NoteIcon(tt.note))
		})
	}
}

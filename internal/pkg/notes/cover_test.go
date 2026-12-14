package notes

import (
	"testing"

	"bnn/internal/models"

	"github.com/stretchr/testify/assert"
)

func TestNoteCover(t *testing.T) {
	tests := []struct {
		name     string
		note     models.Note
		expected *Cover
	}{
		{name: "no cover", note: models.Note{}},
		{
			name:     "image",
			note:     models.Note{Header: "/headers/a.webp"},
			expected: &Cover{Kind: "image", URL: "/headers/a.webp"},
		},
		{
			name:     "preset",
			note:     models.Note{CoverPreset: "lagoon", CoverColor: "#73B0FFFF"},
			expected: &Cover{Kind: "preset", PresetID: "lagoon", Color: "#73B0FFFF"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, NoteCover(tt.note))
		})
	}
}

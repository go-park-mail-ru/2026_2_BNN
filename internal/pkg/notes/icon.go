package notes

import "bnn/internal/models"

type Icon struct {
	Kind       string `json:"kind"`
	ID         string `json:"id,omitempty"`
	Background string `json:"background,omitempty"`
	URL        string `json:"url,omitempty"`
}

func NoteIcon(note models.Note) *Icon {
	if note.IconImage != "" {
		return &Icon{Kind: "image", URL: note.IconImage}
	}
	if note.IconPreset != "" {
		return &Icon{Kind: "preset", ID: note.IconPreset, Background: note.IconColor}
	}
	return nil
}

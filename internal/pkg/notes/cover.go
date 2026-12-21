package notes

import "bnn/internal/models"

type Cover struct {
	Kind     string `json:"kind"`
	PresetID string `json:"preset_id,omitempty"`
	Color    string `json:"color,omitempty"`
	URL      string `json:"url,omitempty"`
}

func NoteCover(note models.Note) *Cover {
	if note.Header != "" {
		return &Cover{Kind: "image", URL: note.Header}
	}
	if note.CoverPreset != "" {
		return &Cover{Kind: "preset", PresetID: note.CoverPreset, Color: note.CoverColor}
	}
	return nil
}

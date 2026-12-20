package notes

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHasPreset(t *testing.T) {
	assert.True(t, HasPreset(IconPresets, "chef-hat"))
	assert.True(t, HasPreset(CoverPresets, "petals"))
	assert.True(t, HasPreset(PaletteColors, "#9AA8BAFF"))
	assert.False(t, HasPreset(CoverPresets, "book"))
	assert.False(t, HasPreset(PaletteColors, "#9aa8baff"))
	assert.False(t, HasPreset(IconPresets, ""))
}

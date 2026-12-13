package aitools

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMarkdownToBlocks(t *testing.T) {
	blocks, warnings, err := markdownToBlocks("# Большой заголовок\n\n### Мелкий\n\n- [ ] купить **молоко**\n- [x] хлеб\n\nпросто текст")
	require.NoError(t, err)
	assert.Empty(t, warnings)

	var got []string
	for _, b := range blocks {
		got = append(got, string(b))
	}
	assert.Equal(t, []string{
		`{"type":"heading","text":"Большой заголовок"}`,
		`{"type":"subtitle","text":"Мелкий"}`,
		`{"type":"checklist","text":"купить ` + "молоко" + `","checked":false}`,
		`{"type":"checklist","text":"хлеб","checked":true}`,
		`{"type":"text","text":"просто текст"}`,
	}, got)
}

func TestMarkdownToBlocksWarnings(t *testing.T) {
	blocks, warnings, err := markdownToBlocks("| a | b |\n|---|---|\n| 1 | 2 |")
	require.NoError(t, err)
	assert.Len(t, blocks, 1)
	assert.Equal(t, []string{"table_as_text"}, warnings)
	assert.Equal(t, "\nЧасть разметки упрощена: table_as_text", formatWarnings(warnings))
	assert.Empty(t, formatWarnings(nil))
}

func TestMarkdownToBlocksErrors(t *testing.T) {
	tests := []struct {
		name string
		text string
		want error
	}{
		{"empty", "", errEmptyMarkdown},
		{"spaces", "  \n\n  ", errEmptyMarkdown},
		{"too long", strings.Repeat("я", maxMarkdownRunes+1), errMarkdownTooLong},
		{"too many blocks", strings.Repeat("абзац\n\n", maxNewBlocks+1), errTooManyNewBlocks},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := markdownToBlocks(tt.text)
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

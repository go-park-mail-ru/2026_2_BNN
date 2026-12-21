package importmd

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseTextKeepsFirstHeading(t *testing.T) {
	blocks, warnings, err := ParseText("# Итог\n\nГотово.\n\n```python\nif True:\n\n\tprint(\"<a&b>\")\n```")
	require.NoError(t, err)
	require.Empty(t, warnings)
	require.Equal(t, []Block{
		{Type: "heading", Text: "Итог"},
		{Type: "text", Text: "Готово."},
		{Type: "code", Text: "if True:\n\n\tprint(\"<a&b>\")", Language: "python"},
	}, blocks)
}

func TestParseTextEmpty(t *testing.T) {
	blocks, warnings, err := ParseText("")
	require.NoError(t, err)
	require.Empty(t, blocks)
	require.Empty(t, warnings)
}

func TestParseTextInvalidUTF8(t *testing.T) {
	_, _, err := ParseText("\xff")
	require.Error(t, err)
}

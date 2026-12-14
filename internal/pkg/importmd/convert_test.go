package importmd

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseConvertsBlocksInOrder(t *testing.T) {
	source := []byte("# План **работ**\n\n" +
		"Текст с **жирным**, *курсивом* и ~~зачёркиванием~~.\n\n" +
		"## Раздел\n\n### Подраздел\n\n" +
		"> Цитата\n\n" +
		"- Пункт\n\n" +
		"1. Шаг\n\n" +
		"- [ ] Проверить\n- [x] Сохранить\n")

	doc, err := Parse("draft.md", source)
	require.NoError(t, err)
	require.Equal(t, "План работ", doc.Title)
	require.Empty(t, doc.Warnings)

	unchecked, checked := false, true
	require.Equal(t, []Block{
		{
			Type: "text",
			Text: "Текст с \uE000жирным\uE001, \uE002курсивом\uE003 и \uE006зачёркиванием\uE007.",
		},
		{Type: "heading", Text: "Раздел"},
		{Type: "subtitle", Text: "Подраздел"},
		{Type: "quote", Text: "Цитата"},
		{Type: "bulleted", Text: "Пункт"},
		{Type: "numbered", Text: "Шаг"},
		{Type: "checklist", Text: "Проверить", Checked: &unchecked},
		{Type: "checklist", Text: "Сохранить", Checked: &checked},
	}, doc.Blocks)

	content, err := json.Marshal(doc.Blocks[6])
	require.NoError(t, err)
	require.JSONEq(t, `{"type":"checklist","text":"Проверить","checked":false}`, string(content))
}

func TestParseUsesFilenameAndPreservesUnsupportedContent(t *testing.T) {
	source := []byte("\xef\xbb\xbfПример `один\r\nдва`.\r\n\r\n" +
		"```go\r\nprintln(1)\r\n```\r\n")

	doc, err := Parse(`C:\notes\Черновик.md`, source)
	require.NoError(t, err)
	require.Equal(t, "Черновик", doc.Title)
	require.Equal(t, []Block{
		{Type: "text", Text: "Пример один два."},
		{Type: "code", Text: "println(1)", Language: "go"},
	}, doc.Blocks)
	require.Equal(t, []string{"inline_code_as_text"}, doc.Warnings)
}

func TestParseTablePreservesLinkDestination(t *testing.T) {
	source := []byte("# [План](https://example.com/plan)\n\n" +
		"| Ресурс |\n| --- |\n| [**Spec**](https://example.com/spec) |\n")

	doc, err := Parse("plan.md", source)
	require.NoError(t, err)
	require.Equal(t, "План", doc.Title)
	require.Equal(t, []Block{
		{Type: "table", Rows: [][]string{{"Ресурс"}, {"Spec (https://example.com/spec)"}}},
	}, doc.Blocks)
	require.Equal(t, []string{"link_as_text"}, doc.Warnings)
}

func TestParseRejectsInvalidInput(t *testing.T) {
	_, err := Parse("empty.md", []byte("\xef\xbb\xbf \r\n\t"))
	require.ErrorIs(t, err, errEmptyMarkdown)

	_, err = Parse("invalid.md", []byte{0xff})
	require.ErrorIs(t, err, errInvalidUTF8)
}

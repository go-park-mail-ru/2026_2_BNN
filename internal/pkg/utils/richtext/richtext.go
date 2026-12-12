package richtext

import "strings"

// Невидимые символы, которыми редактор отмечает форматирование внутри текста блока.
const (
	BoldOpen       = ''
	BoldClose      = ''
	ItalicOpen     = ''
	ItalicClose    = ''
	UnderlineOpen  = ''
	UnderlineClose = ''
	StrikeOpen     = ''
	StrikeClose    = ''
)

// У подчёркивания нет пары в Markdown, поэтому его просто убираем.
var toMarkdown = strings.NewReplacer(
	string(BoldOpen), "**",
	string(BoldClose), "**",
	string(ItalicOpen), "*",
	string(ItalicClose), "*",
	string(UnderlineOpen), "",
	string(UnderlineClose), "",
	string(StrikeOpen), "~~",
	string(StrikeClose), "~~",
)

// ToMarkdown переводит текст блока с отметками форматирования в Markdown.
func ToMarkdown(text string) string {
	return toMarkdown.Replace(text)
}

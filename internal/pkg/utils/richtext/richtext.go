package richtext

import "strings"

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

func ToMarkdown(text string) string {
	return toMarkdown.Replace(text)
}

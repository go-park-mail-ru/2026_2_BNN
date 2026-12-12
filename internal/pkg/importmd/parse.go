package importmd

import (
	"bytes"
	"errors"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

var (
	errEmptyMarkdown = errors.New("markdown file is empty")
	errInvalidUTF8   = errors.New("markdown file must be valid UTF-8")
)

var markdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
)

func parseDocument(source []byte) (ast.Node, []byte, error) {
	source = bytes.TrimPrefix(source, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(source) {
		return nil, nil, errInvalidUTF8
	}
	if len(bytes.TrimSpace(source)) == 0 {
		return nil, nil, errEmptyMarkdown
	}
	source = bytes.ReplaceAll(source, []byte("\r\n"), []byte("\n"))
	document := markdown.Parser().Parse(text.NewReader(source))
	return document, source, nil
}

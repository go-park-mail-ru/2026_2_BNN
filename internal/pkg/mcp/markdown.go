package mcp

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"bnn/internal/pkg/importmd"
)

const (
	maxMarkdownRunes = 20000
	maxNewBlocks     = 100

	// importmd забирает первый заголовок "# ..." в название заметки.
	// Ставим служебный заголовок, чтобы весь текст модели стал блоками.
	markdownFile        = "x.md"
	markdownPlaceholder = "# x\n\n"
)

var (
	errEmptyMarkdown    = errors.New("markdown пустой: передай текст, который нужно добавить")
	errMarkdownTooLong  = errors.New("markdown слишком длинный: не больше 20000 символов за вызов, раздели текст на части")
	errTooManyNewBlocks = errors.New("слишком много блоков: не больше 100 за вызов, раздели текст на части")
)

// markdownToBlocks превращает Markdown в содержимое блоков через импорт Markdown.
func markdownToBlocks(text string) ([][]byte, []string, error) {
	if utf8.RuneCountInString(text) > maxMarkdownRunes {
		return nil, nil, errMarkdownTooLong
	}

	doc, err := importmd.Parse(markdownFile, []byte(markdownPlaceholder+text))
	if err != nil {
		return nil, nil, errInvalidArgs
	}
	if len(doc.Blocks) == 0 {
		return nil, nil, errEmptyMarkdown
	}
	if len(doc.Blocks) > maxNewBlocks {
		return nil, nil, errTooManyNewBlocks
	}

	blocks := make([][]byte, 0, len(doc.Blocks))
	for _, block := range doc.Blocks {
		content, err := json.Marshal(block)
		if err != nil {
			return nil, nil, errInternal
		}
		blocks = append(blocks, content)
	}

	return blocks, doc.Warnings, nil
}

func formatWarnings(warnings []string) string {
	if len(warnings) == 0 {
		return ""
	}
	return "\nЧасть разметки упрощена: " + strings.Join(warnings, ", ")
}

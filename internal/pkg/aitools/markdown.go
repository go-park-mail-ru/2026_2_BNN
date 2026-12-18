package aitools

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
)

var (
	errEmptyMarkdown    = errors.New("markdown пустой: передай текст, который нужно добавить")
	errMarkdownTooLong  = errors.New("markdown слишком длинный: не больше 20000 символов за вызов, раздели текст на части")
	errTooManyNewBlocks = errors.New("слишком много блоков: не больше 100 за вызов, раздели текст на части")
)

func markdownToBlocks(text string) ([][]byte, []string, error) {
	if utf8.RuneCountInString(text) > maxMarkdownRunes {
		return nil, nil, errMarkdownTooLong
	}

	parsed, warnings, err := importmd.ParseText(text)
	if err != nil {
		return nil, nil, errInvalidArgs
	}
	if len(parsed) == 0 {
		return nil, nil, errEmptyMarkdown
	}
	if len(parsed) > maxNewBlocks {
		return nil, nil, errTooManyNewBlocks
	}

	blocks := make([][]byte, 0, len(parsed))
	for _, block := range parsed {
		content, err := json.Marshal(block)
		if err != nil {
			return nil, nil, errInternal
		}
		blocks = append(blocks, content)
	}

	return blocks, warnings, nil
}

func formatWarnings(warnings []string) string {
	if len(warnings) == 0 {
		return ""
	}
	return "\nЧасть разметки упрощена: " + strings.Join(warnings, ", ")
}

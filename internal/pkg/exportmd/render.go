package exportmd

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"bnn/internal/models"
	"bnn/internal/pkg/notes"
)

type blockContent struct {
	Type     string          `json:"type"`
	Text     string          `json:"text"`
	Checked  bool            `json:"checked"`
	Rows     json.RawMessage `json:"rows"`
	Language json.RawMessage `json:"language"`
}

func Render(note models.Note) (string, error) {
	title := strings.TrimSpace(singleLine(note.Title))
	if title == "" {
		title = "Без названия"
	}

	var out strings.Builder
	out.WriteString("# " + escapeText(title) + "\n")

	previousList := ""
	number := 0

	for _, block := range note.Blocks {
		var content blockContent
		if err := json.Unmarshal(block.Content, &content); err != nil {
			return "", fmt.Errorf("decode block %s: %w", block.ID, err)
		}

		switch content.Type {
		case "table":
			var rows [][]string
			if content.Rows != nil {
				if err := json.Unmarshal(content.Rows, &rows); err != nil {
					return "", fmt.Errorf("decode rows for block %s: %w", block.ID, err)
				}
			}
			writeTable(&out, rows)
			previousList = ""
			continue
		case "code":
			var language string
			if content.Language != nil {
				if err := json.Unmarshal(content.Language, &language); err != nil {
					return "", fmt.Errorf("decode language for block %s: %w", block.ID, err)
				}
			}
			writeCode(&out, language, content.Text)
			previousList = ""
			continue
		}

		list, prefix, continuation := "", "", ""
		text := renderInline(normalizeNewlines(content.Text))

		switch content.Type {
		case "heading":
			prefix, text = "## ", singleLine(text)
		case "subtitle":
			prefix, text = "### ", singleLine(text)
		case "quote":
			prefix, continuation = "> ", "> "
		case "bulleted":
			list, prefix, continuation = "bullet", "- ", "  "
		case "numbered":
			if previousList != "numbered" {
				number = 0
			}
			number++
			list = "numbered"
			prefix = strconv.Itoa(number) + ". "
			continuation = strings.Repeat(" ", len(prefix))
		case "checklist":
			list, continuation = "bullet", "  "
			prefix = "- [ ] "
			if content.Checked {
				prefix = "- [x] "
			}
		case "image":
			text = withLabel("Изображение", text)
		case "file":
			text = withLabel("Файл", text)
		case "subnote":
			text = withLabel("Дочерняя заметка", text)
		default:
			// Старые текстовые блоки могут не иметь поля type.
			if strings.TrimSpace(text) == "" {
				continue
			}
		}

		if list == "" || list != previousList {
			_ = out.WriteByte('\n')
		}

		writeBlock(&out, prefix, continuation, text)
		previousList = list
	}

	return out.String(), nil
}

func writeTable(out *strings.Builder, rows [][]string) {
	if len(rows) == 0 || len(rows[0]) == 0 {
		return
	}

	_ = out.WriteByte('\n')
	for i, row := range rows {
		_ = out.WriteByte('|')
		for _, cell := range row {
			_ = out.WriteByte(' ')
			out.WriteString(escapeTableCell(cell))
			out.WriteString(" |")
		}
		_ = out.WriteByte('\n')

		if i == 0 {
			_ = out.WriteByte('|')
			out.WriteString(strings.Repeat(" --- |", len(row)))
			_ = out.WriteByte('\n')
		}
	}
}

func escapeTableCell(cell string) string {
	cell = normalizeNewlines(cell)
	withoutLeading := strings.TrimLeft(cell, " \t")
	core := strings.TrimRight(withoutLeading, " \t")

	return indentEscaper.Replace(cell[:len(cell)-len(withoutLeading)]) +
		strings.ReplaceAll(escapeText(core), "\n", "&#10;") +
		indentEscaper.Replace(withoutLeading[len(core):])
}

func writeCode(out *strings.Builder, language, text string) {
	if !notes.ValidCodeLanguage(language) {
		language = ""
	}

	size, run := 3, 0
	for _, char := range text {
		if char == '~' {
			run++
			size = max(size, run+1)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("~", size)

	_ = out.WriteByte('\n')
	out.WriteString(fence)
	out.WriteString(language)
	_ = out.WriteByte('\n')
	out.WriteString(normalizeNewlines(text))
	_ = out.WriteByte('\n')
	out.WriteString(fence)
	_ = out.WriteByte('\n')
}

func writeBlock(out *strings.Builder, prefix, continuation, text string) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if i == 0 {
			out.WriteString(prefix)
		} else {
			out.WriteString(continuation)
		}

		out.WriteString(escapeLineStart(line))
		if i < len(lines)-1 {
			_ = out.WriteByte('\\')
		}
		_ = out.WriteByte('\n')
	}
}

var indentEscaper = strings.NewReplacer(" ", "&#32;", "\t", "&#9;")

func escapeLineStart(line string) string {
	rest := strings.TrimLeft(line, " \t")
	if len(rest) < len(line) {
		return indentEscaper.Replace(line[:len(line)-len(rest)]) + rest
	}

	if strings.HasPrefix(line, "-") ||
		strings.HasPrefix(line, "+") ||
		strings.HasPrefix(line, "=") {
		return `\` + line
	}

	rest = strings.TrimLeft(line, "0123456789")
	digits := len(line) - len(rest)
	if digits > 0 && rest != "" && (rest[0] == '.' || rest[0] == ')') {
		if len(rest) == 1 || rest[1] == ' ' || rest[1] == '\t' {
			return line[:digits] + `\` + rest
		}
	}

	return line
}

func withLabel(label, text string) string {
	if strings.TrimSpace(text) == "" {
		return label
	}
	return label + ": " + text
}

func normalizeNewlines(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(text, "\r", "\n")
}

func singleLine(text string) string {
	return strings.ReplaceAll(normalizeNewlines(text), "\n", " ")
}

type inlineMark struct {
	close     rune
	delimiter string
}

var inlineMarks = map[rune]inlineMark{
	'\uE000': {close: '\uE001', delimiter: "**"},
	'\uE002': {close: '\uE003', delimiter: "*"},
	'\uE004': {close: '\uE005', delimiter: ""},
	'\uE006': {close: '\uE007', delimiter: "~~"},
}

func renderInline(value string) string {
	type span struct {
		mark inlineMark
		text strings.Builder
	}

	root := &span{}
	stack := []*span{root}

	for _, char := range value {
		if mark, ok := inlineMarks[char]; ok {
			if len(stack) < 65 {
				stack = append(stack, &span{mark: mark})
			}
			continue
		}

		current := stack[len(stack)-1]
		switch char {
		case '\uE001', '\uE003', '\uE005', '\uE007':
			if len(stack) == 1 || current.mark.close != char {
				continue
			}

			stack = stack[:len(stack)-1]
			parent := &stack[len(stack)-1].text
			text := current.text.String()
			content := strings.TrimSpace(text)
			if content == "" || current.mark.delimiter == "" {
				parent.WriteString(text)
				continue
			}

			start := strings.Index(text, content)
			end := start + len(content)
			parent.WriteString(text[:start])
			parent.WriteString(current.mark.delimiter + content + current.mark.delimiter)
			parent.WriteString(text[end:])
		default:
			writeEscapedRune(&current.text, char)
		}
	}

	for len(stack) > 1 {
		last := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		stack[len(stack)-1].text.WriteString(last.text.String())
	}

	return root.text.String()
}

func escapeText(value string) string {
	var out strings.Builder
	for _, char := range value {
		writeEscapedRune(&out, char)
	}
	return out.String()
}

func writeEscapedRune(out *strings.Builder, char rune) {
	switch char {
	case '\\', '`', '*', '_', '[', ']', '<', '>', '#', '~', '|', '&':
		_ = out.WriteByte('\\')
	}
	_, _ = out.WriteRune(char)
}

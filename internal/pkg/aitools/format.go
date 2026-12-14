package aitools

//go:generate go tool easyjson -all format.go

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"bnn/internal/models"
	"bnn/internal/pkg/utils/richtext"

	"github.com/samber/lo"
	uuid "github.com/satori/go.uuid"
)

const (
	blockHeading   = "heading"
	blockSubtitle  = "subtitle"
	blockBulleted  = "bulleted"
	blockNumbered  = "numbered"
	blockChecklist = "checklist"
	blockQuote     = "quote"
	blockFile      = "file"
	blockImage     = "image"

	roleOwner  = "owner"
	roleEditor = "editor"
	roleViewer = "viewer"

	untitled    = "Без названия"
	noNotes     = "Заметок нет"
	emptyNote   = "Заметка пустая"
	treeIndent  = "  "
	maxSnippet  = 200
	snippetMore = "…"
)

type blockContent struct {
	Type    string `json:"type"`
	Text    string `json:"text"`
	Checked bool   `json:"checked"`
}

func formatNotes(list []models.Note) string {
	if len(list) == 0 {
		return noNotes
	}

	var b strings.Builder
	for _, n := range list {
		b.WriteString("- " + noteLine(n, true) + "\n")
	}

	return b.String()
}

func formatNoteTree(list []models.Note) string {
	if len(list) == 0 {
		return noNotes
	}

	inList := make(map[uuid.UUID]bool, len(list))
	children := make(map[uuid.UUID][]models.Note)
	for _, n := range list {
		inList[n.ID] = true
	}

	var roots []models.Note
	for _, n := range list {
		if n.ParentNoteID != nil && inList[*n.ParentNoteID] {
			children[*n.ParentNoteID] = append(children[*n.ParentNoteID], n)
			continue
		}
		roots = append(roots, n)
	}

	var b strings.Builder
	var write func(n models.Note, depth int)
	write = func(n models.Note, depth int) {
		b.WriteString(strings.Repeat(treeIndent, depth) + "- " + noteLine(n, depth == 0) + "\n")
		for _, child := range children[n.ID] {
			write(child, depth+1)
		}
	}
	for _, n := range roots {
		write(n, 0)
	}

	return b.String()
}

func noteLine(n models.Note, withParent bool) string {
	line := lo.CoalesceOrEmpty(n.Title, untitled) + " (id: " + n.ID.String()
	if n.Role != "" {
		line += ", роль: " + roleName(n.Role)
	}
	if withParent && n.ParentNoteID != nil {
		line += ", родитель: " + n.ParentNoteID.String()
	}

	return line + ", изменена: " + n.UpdatedAt.Format(time.DateOnly) + ")"
}

func roleName(role string) string {
	switch role {
	case roleOwner:
		return "владелец"
	case roleEditor:
		return "редактор"
	case roleViewer:
		return "читатель"
	default:
		return role
	}
}

func formatNote(n models.Note, children []models.Note) string {
	var b strings.Builder
	b.WriteString("# " + lo.CoalesceOrEmpty(n.Title, untitled) + "\n")

	if n.Role != "" {
		b.WriteString("Роль: " + roleName(n.Role) + "\n")
	}
	if len(n.Tags) > 0 {
		names := lo.Map(n.Tags, func(t models.Tag, _ int) string { return t.Name })
		b.WriteString("Теги: " + strings.Join(names, ", ") + "\n")
	}
	b.WriteString("\n")

	if len(n.Blocks) == 0 {
		b.WriteString(emptyNote + "\n")
	}

	number := 0
	for _, block := range n.Blocks {
		content, ok := parseBlock(block)
		if !ok {
			continue
		}

		number = lo.Ternary(content.Type == blockNumbered, number+1, 0)
		b.WriteString(formatBlock(content, number) + blockSuffix(block) + "\n")
	}

	if len(children) > 0 {
		b.WriteString("\nПодзаметки:\n")
		for _, child := range children {
			b.WriteString("- " + lo.CoalesceOrEmpty(child.Title, untitled) + " (id: " + child.ID.String() + ")\n")
		}
	}

	return b.String()
}

func parseBlock(block models.Block) (blockContent, bool) {
	var content blockContent
	if err := json.Unmarshal(block.Content, &content); err != nil {
		return blockContent{}, false
	}
	switch content.Type {
	case "table":
		text, err := tablePlainText(block.Content)
		if err != nil {
			return blockContent{}, false
		}
		content.Text = text
	case "code":
		// Preserve the original source.
	default:
		content.Text = richtext.ToMarkdown(content.Text)
	}

	return content, true
}

func tablePlainText(raw []byte) (string, error) {
	var table struct {
		Rows [][]string `json:"rows"`
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		return "", err
	}

	rows := make([]string, 0, len(table.Rows))
	for _, row := range table.Rows {
		rows = append(rows, strings.Join(row, " | "))
	}
	return strings.Join(rows, "\n"), nil
}

func blockSuffix(block models.Block) string {
	return "  (block: " + block.ID.String() + ")"
}

func snippet(text string) string {
	if utf8.RuneCountInString(text) <= maxSnippet {
		return text
	}

	return string([]rune(text)[:maxSnippet]) + snippetMore
}

func formatBlock(content blockContent, number int) string {
	switch content.Type {
	case blockHeading:
		return "## " + content.Text
	case blockSubtitle:
		return "### " + content.Text
	case blockBulleted:
		return "- " + content.Text
	case blockNumbered:
		return strconv.Itoa(number) + ". " + content.Text
	case blockChecklist:
		return lo.Ternary(content.Checked, "- [x] ", "- [ ] ") + content.Text
	case blockQuote:
		return "> " + content.Text
	case blockFile:
		return "[файл] " + content.Text
	case blockImage:
		return "[картинка] " + content.Text
	default:
		return content.Text
	}
}

package mcp

import (
	"strings"
	"testing"
	"time"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
)

func TestFormatNotes(t *testing.T) {
	id, parentID := uuid.NewV4(), uuid.NewV4()
	updated := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		list []models.Note
		want string
	}{
		{"empty", nil, noNotes},
		{"title", []models.Note{{ID: id, Title: "Учёба", UpdatedAt: updated}},
			"- Учёба (id: " + id.String() + ", изменена: 2026-12-01)\n"},
		{"untitled with parent", []models.Note{{ID: id, ParentNoteID: &parentID, UpdatedAt: updated}},
			"- " + untitled + " (id: " + id.String() + ", родитель: " + parentID.String() + ", изменена: 2026-12-01)\n"},
		{"role", []models.Note{{ID: id, Title: "Общая", Role: roleEditor, UpdatedAt: updated}},
			"- Общая (id: " + id.String() + ", роль: редактор, изменена: 2026-12-01)\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, formatNotes(tt.list))
		})
	}
}

func TestFormatNote(t *testing.T) {
	id := uuid.NewV4()
	block := func(content string) models.Block {
		return models.Block{ID: id, Content: []byte(content)}
	}
	suffix := "  (block: " + id.String() + ")\n"

	tests := []struct {
		name string
		note models.Note
		want string
	}{
		{"empty", models.Note{}, "# " + untitled + "\n\n" + emptyNote + "\n"},
		{"tags", models.Note{Title: "План", Role: roleOwner, Tags: []models.Tag{{Name: "учёба"}, {Name: "го"}}},
			"# План\nРоль: владелец\nТеги: учёба, го\n\n" + emptyNote + "\n"},
		{"blocks", models.Note{Title: "План", Blocks: []models.Block{
			block(`{"type":"heading","text":"Неделя"}`),
			block(`{"type":"subtitle","text":"Понедельник"}`),
			block(`{"type":"bulleted","text":"купить"}`),
			block(`{"type":"numbered","text":"раз"}`),
			block(`{"type":"numbered","text":"два"}`),
			block(`{"type":"text","text":"обычный \uE000жирный\uE001"}`),
			block(`{"type":"numbered","text":"снова"}`),
			block(`{"type":"checklist","text":"сдать","checked":true}`),
			block(`{"type":"checklist","text":"сделать"}`),
			block(`{"type":"quote","text":"цитата"}`),
			block(`{"type":"file","text":"отчёт.pdf"}`),
			block(`{"type":"image","text":"фото.png"}`),
			block(`не json`),
		}}, "# План\n\n" +
			"## Неделя" + suffix +
			"### Понедельник" + suffix +
			"- купить" + suffix +
			"1. раз" + suffix +
			"2. два" + suffix +
			"обычный **жирный**" + suffix +
			"1. снова" + suffix +
			"- [x] сдать" + suffix +
			"- [ ] сделать" + suffix +
			"> цитата" + suffix +
			"[файл] отчёт.pdf" + suffix +
			"[картинка] фото.png" + suffix},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, formatNote(tt.note, nil))
		})
	}
}

func TestFormatNoteTree(t *testing.T) {
	root, child, grandchild, orphan, missing := uuid.NewV4(), uuid.NewV4(), uuid.NewV4(), uuid.NewV4(), uuid.NewV4()
	updated := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	line := func(title string, id uuid.UUID, extra string) string {
		return title + " (id: " + id.String() + extra + ", изменена: 2026-12-01)\n"
	}

	assert.Equal(t, noNotes, formatNoteTree(nil))

	// Подзаметка может прийти в списке раньше родителя.
	list := []models.Note{
		{ID: grandchild, ParentNoteID: &child, Title: "Внучка", UpdatedAt: updated},
		{ID: root, Title: "Корень", Role: roleOwner, UpdatedAt: updated},
		{ID: child, ParentNoteID: &root, Title: "Дочка", Role: roleOwner, UpdatedAt: updated},
		{ID: orphan, ParentNoteID: &missing, Title: "Без родителя в списке", Role: roleViewer, UpdatedAt: updated},
	}
	assert.Equal(t,
		"- "+line("Корень", root, ", роль: владелец")+
			"  - "+line("Дочка", child, ", роль: владелец")+
			"    - "+line("Внучка", grandchild, "")+
			"- "+line("Без родителя в списке", orphan, ", роль: читатель, родитель: "+missing.String()),
		formatNoteTree(list))
}

func TestRoleName(t *testing.T) {
	assert.Equal(t, "владелец", roleName(roleOwner))
	assert.Equal(t, "редактор", roleName(roleEditor))
	assert.Equal(t, "читатель", roleName(roleViewer))
	assert.Equal(t, "admin", roleName("admin"))
}

func TestSnippet(t *testing.T) {
	assert.Equal(t, "коротко", snippet("коротко"))
	long := strings.Repeat("я", maxSnippet+10)
	assert.Equal(t, strings.Repeat("я", maxSnippet)+snippetMore, snippet(long))
}

package mcp

import (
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, formatNotes(tt.list))
		})
	}
}

func TestFormatNote(t *testing.T) {
	checkID := uuid.NewV4()
	block := func(content string) models.Block {
		return models.Block{ID: checkID, Content: []byte(content)}
	}

	tests := []struct {
		name string
		note models.Note
		want string
	}{
		{"empty", models.Note{}, "# " + untitled + "\n\n" + emptyNote},
		{"tags", models.Note{Title: "План", Tags: []models.Tag{{Name: "учёба"}, {Name: "го"}}},
			"# План\nТеги: учёба, го\n\n" + emptyNote},
		{"blocks", models.Note{Title: "План", Blocks: []models.Block{
			block(`{"type":"heading","text":"Неделя"}`),
			block(`{"type":"subtitle","text":"Понедельник"}`),
			block(`{"type":"bulleted","text":"купить"}`),
			block(`{"type":"numbered","text":"раз"}`),
			block(`{"type":"numbered","text":"два"}`),
			block(`{"type":"text","text":"обычный"}`),
			block(`{"type":"numbered","text":"снова"}`),
			block(`{"type":"checklist","text":"сдать","checked":true}`),
			block(`{"type":"checklist","text":"сделать"}`),
			block(`{"type":"quote","text":"цитата"}`),
			block(`{"type":"file","text":"отчёт.pdf"}`),
			block(`{"type":"image","text":"фото.png"}`),
			block(`не json`),
		}}, "# План\n\n" +
			"## Неделя\n" +
			"### Понедельник\n" +
			"• купить\n" +
			"1. раз\n" +
			"2. два\n" +
			"обычный\n" +
			"1. снова\n" +
			"[x] сдать  (block: " + checkID.String() + ")\n" +
			"[ ] сделать  (block: " + checkID.String() + ")\n" +
			"> цитата\n" +
			"[файл] отчёт.pdf\n" +
			"[картинка] фото.png\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, formatNote(tt.note))
		})
	}
}

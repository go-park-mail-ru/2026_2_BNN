package exportpdf

import (
	"strings"
	"testing"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
)

func TestBuildDocumentIgnoresRowsOnTextBlock(t *testing.T) {
	note := models.Note{
		Blocks: []models.Block{
			{Content: []byte(`{"type":"text","text":"Старый блок","rows":3}`)},
		},
	}
	files, err := (&Handler{}).buildDocument(t.Context(), uuid.Nil, note)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.name == "index.html" && strings.Contains(string(file.data), "<p>Старый блок</p>") {
			return
		}
	}
	t.Fatal("text block missing from rendered document")
}

func TestRenderInline(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "plain text",
			text: "Привет",
			want: "Привет",
		},
		{
			name: "bold",
			text: "Текст \uE000жирный\uE001",
			want: "Текст <strong>жирный</strong>",
		},
		{
			name: "nested formatting",
			text: "\uE000жирный \uE002курсив\uE003\uE001",
			want: "<strong>жирный <em>курсив</em></strong>",
		},
		{
			name: "underline and strike",
			text: "\uE004А\uE005 \uE006Б\uE007",
			want: "<u>А</u> <s>Б</s>",
		},
		{
			name: "HTML must be escaped",
			text: "\uE000<script>alert(1)</script>\uE001",
			want: "<strong>&lt;script&gt;alert(1)&lt;/script&gt;</strong>",
		},
		{
			name: "unmatched markers",
			text: "\uE000текст\uE007",
			want: "текст",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := renderInline(test.text)
			if got != test.want {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}

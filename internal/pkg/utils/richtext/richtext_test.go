package richtext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestToMarkdown(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{"plain", "просто текст", "просто текст"},
		{"bold", "очень важно", "очень **важно**"},
		{"italic", "курсив", "*курсив*"},
		{"underline", "подчёркнуто", "подчёркнуто"},
		{"strike", "старое новое", "~~старое~~ новое"},
		{"nested", "оба", "***оба***"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ToMarkdown(tt.text))
		})
	}
}

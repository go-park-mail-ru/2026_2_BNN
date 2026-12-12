package exportpdf

import "testing"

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

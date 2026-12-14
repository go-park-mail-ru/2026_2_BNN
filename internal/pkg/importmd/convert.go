package importmd

import (
	"bufio"
	"html"
	"path"
	"slices"
	"strings"

	"bnn/internal/pkg/notes"

	"github.com/yuin/goldmark/ast"
	gfm "github.com/yuin/goldmark/extension/ast"
	goldhtml "github.com/yuin/goldmark/renderer/html"
)

type Block struct {
	Type     string     `json:"type"`
	Text     string     `json:"text"`
	Checked  *bool      `json:"checked,omitempty"`
	Rows     [][]string `json:"rows,omitempty"`
	Language string     `json:"language,omitempty"`
}

type Document struct {
	Title    string
	Blocks   []Block
	Warnings []string
}

type converter struct {
	source []byte
	result Document
}

type inlineMode uint8

const (
	inlineTitle inlineMode = iota
	inlineBlock
	inlineCell
)

func Parse(filename string, data []byte) (Document, error) {
	root, source, err := parseDocument(data)
	if err != nil {
		return Document{}, err
	}

	name := path.Base(strings.ReplaceAll(filename, `\`, "/"))
	title := strings.TrimSpace(strings.TrimSuffix(name, path.Ext(name)))
	if title == "" || title == "/" {
		title = "Без названия"
	}

	c := converter{
		source: source,
		result: Document{
			Title:    title,
			Blocks:   []Block{},
			Warnings: []string{},
		},
	}

	first := root.FirstChild()
	if heading, ok := first.(*ast.Heading); ok && heading.Level == 1 {
		if title := strings.TrimSpace(c.inline(heading, inlineTitle)); title != "" {
			c.result.Title = title
			first = first.NextSibling()
		}
	}

	for node := first; node != nil; node = node.NextSibling() {
		c.convertBlock(node, "text")
	}

	return c.result, nil
}

func (c *converter) convertBlock(node ast.Node, kind string) {
	switch n := node.(type) {
	case *ast.Paragraph, *ast.TextBlock:
		c.add(kind, c.inline(node, inlineBlock), nil)

	case *ast.Heading:
		if kind == "text" {
			kind = "heading"
			if n.Level >= 3 {
				kind = "subtitle"
			}
			if n.Level > 3 {
				c.warn("heading_level_simplified")
			}
		}
		c.add(kind, c.inline(n, inlineBlock), nil)

	case *ast.Blockquote:
		for child := n.FirstChild(); child != nil; child = child.NextSibling() {
			c.convertBlock(child, "quote")
		}

	case *ast.List:
		if kind == "quote" {
			c.warn("list_in_quote_flattened")
		}
		c.convertList(n, kind)

	case *gfm.Table:
		var rows [][]string
		for row := n.FirstChild(); row != nil; row = row.NextSibling() {
			var cells []string
			for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
				cells = append(cells, c.inline(cell, inlineCell))
			}
			rows = append(rows, cells)
		}
		c.result.Blocks = append(c.result.Blocks, Block{Type: "table", Rows: rows})

	case *ast.FencedCodeBlock:
		language := string(n.Language(c.source))
		if !notes.ValidCodeLanguage(language) {
			c.warn("code_language_omitted")
			language = ""
		}
		c.addCode(n, language)

	case *ast.CodeBlock:
		c.addCode(n, "")

	case *ast.HTMLBlock:
		c.warn("html_as_text")
		value := string(n.Lines().Value(c.source))
		if n.HasClosure() {
			value += string(n.ClosureLine.Value(c.source))
		}
		c.add(kind, value, nil)

	case *ast.ThematicBreak:
		c.warn("divider_as_text")
		c.add(kind, "---", nil)

	default:
		c.warn("unsupported_block_as_text")
		if value := c.inline(node, inlineBlock); value != "" {
			c.add(kind, value, nil)
		}
	}
}

func (c *converter) convertList(list *ast.List, continuationKind string) {
	kind := "bulleted"
	if list.IsOrdered() {
		kind = "numbered"
		if list.Start != 1 {
			c.warn("list_start_normalized")
		}
	}

	for item := list.FirstChild(); item != nil; item = item.NextSibling() {
		part := item.FirstChild()
		if part == nil {
			c.add(kind, "", nil)
			continue
		}

		// В плотном списке Goldmark использует TextBlock,
		// в списке с пустыми строками между пунктами — Paragraph.
		switch part.(type) {
		case *ast.Paragraph, *ast.TextBlock:
			value := c.inline(part, inlineBlock)
			if checkbox, ok := part.FirstChild().(*gfm.TaskCheckBox); ok {
				checked := checkbox.IsChecked
				c.add("checklist", strings.TrimLeft(value, " \t"), &checked)
			} else {
				c.add(kind, value, nil)
			}
			part = part.NextSibling()
		}

		for ; part != nil; part = part.NextSibling() {
			c.warn("complex_list_flattened")
			c.convertBlock(part, continuationKind)
		}
	}
}

func (c *converter) add(kind, value string, checked *bool) {
	c.result.Blocks = append(c.result.Blocks, Block{
		Type:    kind,
		Text:    value,
		Checked: checked,
	})
}

func (c *converter) addCode(node ast.Node, language string) {
	c.result.Blocks = append(c.result.Blocks, Block{
		Type:     "code",
		Text:     strings.TrimSuffix(string(node.Lines().Value(c.source)), "\n"),
		Language: language,
	})
}

func (c *converter) warn(code string) {
	if !slices.Contains(c.result.Warnings, code) {
		c.result.Warnings = append(c.result.Warnings, code)
	}
}

var markdownText = goldhtml.NewWriter()

func (c *converter) inline(root ast.Node, mode inlineMode) string {
	var result strings.Builder
	writer := bufio.NewWriter(&result)
	styled := mode == inlineBlock

	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		switch n := node.(type) {
		case *ast.Text:
			if entering {
				value := n.Value(c.source)
				if _, inCode := n.Parent().(*ast.CodeSpan); inCode {
					markdownText.RawWrite(writer, []byte(
						strings.ReplaceAll(strings.TrimSuffix(string(value), "\r\n"), "\n", " "),
					))
				} else {
					if n.IsRaw() {
						markdownText.RawWrite(writer, value)
					} else {
						markdownText.Write(writer, value)
					}
					if n.HardLineBreak() {
						_ = writer.WriteByte('\n')
					} else if n.SoftLineBreak() {
						_ = writer.WriteByte(' ')
					}
				}
			}

		case *ast.String:
			if entering {
				if n.IsRaw() || n.IsCode() {
					markdownText.RawWrite(writer, n.Value)
				} else {
					markdownText.Write(writer, n.Value)
				}
			}

		case *ast.Emphasis:
			if styled {
				if n.Level == 2 {
					writeMark(writer, entering, '\uE000', '\uE001')
				} else {
					writeMark(writer, entering, '\uE002', '\uE003')
				}
			}

		case *gfm.Strikethrough:
			if styled {
				writeMark(writer, entering, '\uE006', '\uE007')
			}

		case *ast.CodeSpan:
			if entering && mode != inlineTitle {
				c.warn("inline_code_as_text")
			}

		case *ast.Link:
			if !entering && mode != inlineTitle {
				c.warn("link_as_text")
				markdownText.RawWrite(writer, []byte(" ("+string(n.Destination)+")"))
			}

		case *ast.AutoLink:
			if entering {
				markdownText.RawWrite(writer, n.Label(c.source))
			}

		case *ast.Image:
			if !entering && mode != inlineTitle {
				c.warn("image_as_text")
				markdownText.RawWrite(writer, []byte(" ("+string(n.Destination)+")"))
			}

		case *ast.RawHTML:
			if entering {
				c.warn("html_as_text")
				markdownText.RawWrite(writer, n.Segments.Value(c.source))
			}
		}
		return ast.WalkContinue, nil
	})

	_ = writer.Flush()
	return html.UnescapeString(result.String())
}

func writeMark(writer *bufio.Writer, entering bool, open, close rune) {
	if entering {
		_, _ = writer.WriteRune(open)
	} else {
		_, _ = writer.WriteRune(close)
	}
}

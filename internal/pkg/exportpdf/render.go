package exportpdf

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"io"
	"net/http"
	"strings"

	"bnn/internal/models"

	uuid "github.com/satori/go.uuid"
)

const (
	maxBlocks       = 2000
	maxContentBytes = 2 << 20
	maxHTMLBytes    = 8 << 20
	maxImages       = 100
)

var documentTemplate = template.Must(
	template.ParseFS(resources, "template.html"),
)

type blockContent struct {
	Type         string          `json:"type"`
	Text         string          `json:"text"`
	Checked      bool            `json:"checked"`
	AttachmentID string          `json:"attachmentId"`
	Rows         json.RawMessage `json:"rows"`
}

type documentData struct {
	Title string
	Body  template.HTML
}

func (h *Handler) buildDocument(
	ctx context.Context,
	userID uuid.UUID,
	note models.Note,
) ([]asset, error) {
	if len(note.Blocks) > maxBlocks {
		return nil, fmt.Errorf("%w: too many blocks", errDocument)
	}

	var body strings.Builder
	var files []asset

	totalResources := 0
	totalContent := 0
	imageCount := 0

	for _, name := range []string{
		"Comfortaa-Regular.woff2",
		"Comfortaa-Bold.woff2",
	} {
		data, err := resources.ReadFile("fonts/" + name)
		if err != nil {
			return nil, fmt.Errorf("read PDF font: %w", err)
		}

		totalResources += len(data)
		files = append(files, asset{name: name, data: data})
	}

	listTag := ""

	closeList := func() {
		if listTag != "" {
			body.WriteString("</" + listTag + ">")
			listTag = ""
		}
	}

	for _, block := range note.Blocks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		totalContent += len(block.Content)
		if totalContent > maxContentBytes {
			return nil, fmt.Errorf("%w: content is too large", errDocument)
		}

		var content blockContent
		if err := json.Unmarshal(block.Content, &content); err != nil {
			return nil, fmt.Errorf(
				"%w: decode block %s",
				errDocument,
				block.ID,
			)
		}

		if content.Type == "" {
			content.Type = "text"
		}

		nextList := ""
		switch content.Type {
		case "bulleted":
			nextList = "ul"
		case "numbered":
			nextList = "ol"
		}

		if nextList != listTag {
			closeList()
			if nextList != "" {
				listTag = nextList
				body.WriteString("<" + listTag + ">")
			}
		}

		text := content.Text
		if content.Type != "code" {
			text = renderInline(text)
		}

		switch content.Type {
		case "text":
			body.WriteString("<p>" + text + "</p>")

		case "heading":
			body.WriteString("<h2>" + text + "</h2>")

		case "subtitle":
			body.WriteString("<h3>" + text + "</h3>")

		case "bulleted", "numbered":
			body.WriteString("<li>" + text + "</li>")

		case "quote":
			body.WriteString("<blockquote>" + text + "</blockquote>")

		case "checklist":
			checked := ""
			if content.Checked {
				checked = " checked"
			}
			body.WriteString(
				`<div class="checklist">` +
					`<input type="checkbox" disabled` +
					checked +
					`><div>` + text + `</div></div>`,
			)

		case "code":
			body.WriteString("<pre><code>")
			body.WriteString(html.EscapeString(text))
			body.WriteString("</code></pre>")

		case "table":
			var rows [][]string
			if content.Rows != nil {
				if err := json.Unmarshal(content.Rows, &rows); err != nil {
					return nil, fmt.Errorf("%w: decode rows for block %s: %v", errDocument, block.ID, err)
				}
			}
			body.WriteString("<table>")
			for i, row := range rows {
				tag := "td"
				if i == 0 {
					tag = "th"
				}

				body.WriteString("<tr>")
				for _, cell := range row {
					_, _ = fmt.Fprintf(&body, "<%s>%s</%s>", tag, html.EscapeString(cell), tag)
				}
				body.WriteString("</tr>")
			}
			body.WriteString("</table>")

		case "image":
			imageCount++
			if imageCount > maxImages {
				return nil, fmt.Errorf(
					"%w: too many images",
					errDocument,
				)
			}

			file, err := h.readImage(
				ctx,
				userID,
				note,
				block.ID,
				content.AttachmentID,
			)
			if err != nil {
				return nil, err
			}

			totalResources += len(file.data)
			if totalResources > maxResourcesBytes {
				return nil, fmt.Errorf(
					"%w: images are too large",
					errDocument,
				)
			}

			file.name = fmt.Sprintf("image-%d-%s", imageCount, file.name)
			files = append(files, file)

			body.WriteString(
				`<figure><img src="` + file.name +
					`" alt="` + html.EscapeString(content.Text) +
					`"></figure>`,
			)

		case "file":
			name := content.Text
			if name == "" {
				name = "Прикреплённый файл"
			}
			body.WriteString(
				`<div class="file">Файл: ` +
					html.EscapeString(name) +
					`</div>`,
			)

		case "subnote":
			body.WriteString(
				`<div class="file">Дочерняя заметка</div>`,
			)

		default:
			return nil, fmt.Errorf(
				"%w: unsupported block type %q",
				errDocument,
				content.Type,
			)
		}

		if body.Len() > maxHTMLBytes {
			return nil, fmt.Errorf("%w: HTML is too large", errDocument)
		}
	}

	closeList()

	title := note.Title
	if title == "" {
		title = "Без названия"
	}

	var document bytes.Buffer

	err := documentTemplate.ExecuteTemplate(
		&document,
		"template.html",
		documentData{
			Title: title,
			Body:  template.HTML(body.String()),
		},
	)
	if err != nil {
		return nil, fmt.Errorf("execute PDF template: %w", err)
	}

	files = append(files, asset{
		name: "index.html",
		data: document.Bytes(),
	})

	return files, nil
}

func (h *Handler) readImage(
	ctx context.Context,
	userID uuid.UUID,
	note models.Note,
	blockID uuid.UUID,
	requestedID string,
) (asset, error) {
	var attachmentID uuid.UUID

	for _, item := range note.Attachments {
		if item.BlockID != blockID {
			continue
		}
		if requestedID != "" && item.ID.String() != requestedID {
			continue
		}
		if attachmentID != uuid.Nil {
			return asset{}, fmt.Errorf(
				"%w: ambiguous image attachment",
				errDocument,
			)
		}
		attachmentID = item.ID
	}

	if attachmentID == uuid.Nil {
		return asset{}, fmt.Errorf(
			"%w: image attachment is missing",
			errDocument,
		)
	}

	file, err := h.attachments.GetAttachment(
		ctx,
		userID,
		attachmentID,
	)
	if err != nil {
		return asset{}, err
	}
	if file.Body == nil {
		return asset{}, fmt.Errorf("%w: empty image body", errDocument)
	}
	defer file.Body.Close()

	data, err := io.ReadAll(
		io.LimitReader(file.Body, maxFileBytes+1),
	)
	if err != nil {
		return asset{}, fmt.Errorf("read export image: %w", err)
	}
	if len(data) > maxFileBytes {
		return asset{}, fmt.Errorf("%w: image is too large", errDocument)
	}

	var extension string

	switch http.DetectContentType(data) {
	case "image/png":
		extension = ".png"
	case "image/jpeg":
		extension = ".jpg"
	case "image/webp":
		extension = ".webp"
	case "image/gif":
		extension = ".gif"
	default:
		return asset{}, fmt.Errorf(
			"%w: unsupported image format",
			errDocument,
		)
	}

	return asset{
		name: attachmentID.String() + extension,
		data: data,
	}, nil
}

// Преобразует сохранённые Unicode-маркеры в безопасный HTML
func renderInline(text string) string {
	type mark struct {
		open  rune
		close rune
		tag   string
	}

	marks := []mark{
		{'\uE000', '\uE001', "strong"},
		{'\uE002', '\uE003', "em"},
		{'\uE004', '\uE005', "u"},
		{'\uE006', '\uE007', "s"},
	}

	runes := []rune(text)
	lastClose := make(map[rune]int, 4)

	for index, value := range runes {
		switch value {
		case '\uE001', '\uE003', '\uE005', '\uE007':
			lastClose[value] = index
		}
	}
	stack := make([]mark, 0, 4)
	var out strings.Builder

	for index, current := range runes {
		isMarker := false

		for _, item := range marks {
			if current == item.open {
				isMarker = true

				if len(stack) < 64 && lastClose[item.close] > index {
					out.WriteString("<" + item.tag + ">")
					stack = append(stack, item)
				}
				break
			}

			if current == item.close {
				isMarker = true
				if len(stack) > 0 &&
					stack[len(stack)-1].close == current {
					out.WriteString("</" + item.tag + ">")
					stack = stack[:len(stack)-1]
				}
				break
			}
		}

		if !isMarker {
			out.WriteString(html.EscapeString(string(current)))
		}
	}

	for index := len(stack) - 1; index >= 0; index-- {
		out.WriteString("</" + stack[index].tag + ">")
	}

	return out.String()
}

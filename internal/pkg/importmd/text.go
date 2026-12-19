package importmd

const (
	textFile        = "text.md"
	textPlaceholder = "# x\n\n"
)

func ParseText(text string) ([]Block, []string, error) {
	doc, err := Parse(textFile, []byte(textPlaceholder+text))
	if err != nil {
		return nil, nil, err
	}
	return doc.Blocks, doc.Warnings, nil
}

package notes

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"bnn/internal/models"
)

var codeLanguagePattern = regexp.MustCompile(`^[A-Za-z0-9_+#.-]*$`)

func ValidCodeLanguage(language string) bool {
	return codeLanguagePattern.MatchString(language)
}

// ValidateTypedBlock validates the payload of table and code blocks.
func ValidateTypedBlock(raw []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil
	}

	var kind string
	if err := json.Unmarshal(fields["type"], &kind); err != nil {
		return nil
	}

	switch kind {
	case "table":
		var rows [][]*string
		if err := json.Unmarshal(fields["rows"], &rows); err != nil ||
			len(rows) == 0 || len(rows[0]) == 0 {
			return fmt.Errorf("%w: table rows must be a non-empty matrix", models.ErrValidation)
		}

		width := len(rows[0])
		for _, row := range rows {
			if len(row) != width {
				return fmt.Errorf("%w: table rows must have the same number of cells", models.ErrValidation)
			}
			for _, cell := range row {
				if cell == nil || strings.ContainsRune(*cell, 0) {
					return fmt.Errorf("%w: table cells must contain text", models.ErrValidation)
				}
			}
		}

	case "code":
		var text *string
		if err := json.Unmarshal(fields["text"], &text); err != nil ||
			text == nil || strings.ContainsRune(*text, 0) {
			return fmt.Errorf("%w: code text must be a string", models.ErrValidation)
		}

		if rawLanguage, ok := fields["language"]; ok {
			var language *string
			if err := json.Unmarshal(rawLanguage, &language); err != nil ||
				language == nil || !ValidCodeLanguage(*language) {
				return fmt.Errorf("%w: invalid code language", models.ErrValidation)
			}
		}
	}

	return nil
}

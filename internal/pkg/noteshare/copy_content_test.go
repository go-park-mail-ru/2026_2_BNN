package noteshare

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"bnn/internal/pkg/notes"

	uuid "github.com/satori/go.uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestPrepareSharedNoteCopy(t *testing.T) {
	userID := uuid.NewV4()
	sourceNoteID := uuid.NewV4()
	sourceBlockID := uuid.NewV4()
	sourceAttachmentID := uuid.NewV4()

	body := []byte(fmt.Sprintf(`{
		"id": %q,
		"title": "Shared note",
		"icon": "Book",
		"cover": {
			"kind": "preset",
			"preset_id": "gradient",
			"color": "#FFFFFF"
		},
		"note_icon": {
			"kind": "preset",
			"id": "book",
			"background": "#FFFFFF"
		},
		"tags": ["private tag"],
		"blocks": [
			{
				"id": %q,
				"type": "heading",
				"text": "Heading"
			},
			{
				"type": "checklist",
				"text": "Task",
				"checked": true
			},
			{
				"type": "table",
				"rows": [["A", "B"], ["1", "2"]]
			},
			{
				"type": "code",
				"text": "fmt.Println(1)",
				"language": "go"
			},
			{
				"type": "file",
				"text": "Document",
				"attachment_id": %q
			},
			{
				"type": "subnote",
				"text": "Private child"
			},
			{
				"type": "image",
				"text": "Unavailable image"
			}
		]
	}`,
		sourceNoteID.String(),
		sourceBlockID.String(),
		sourceAttachmentID.String(),
	))

	note, attachments, err := prepareSharedNoteCopy(body, userID)

	require.NoError(t, err)

	assert.NotEqual(t, uuid.Nil, note.ID)
	assert.NotEqual(t, sourceNoteID, note.ID)
	assert.Equal(t, userID, note.CreatedBy)
	assert.Equal(t, "owner", note.Role)
	assert.Equal(t, "Shared note", note.Title)
	assert.Equal(t, "Book", note.Icon)

	assert.Nil(t, note.ParentNoteID)
	assert.Empty(t, note.Tags)

	assert.Equal(t, "gradient", note.CoverPreset)
	assert.Equal(t, "#FFFFFF", note.CoverColor)
	assert.Equal(t, "book", note.IconPreset)
	assert.Equal(t, "#FFFFFF", note.IconColor)

	require.Len(t, note.Blocks, 6)
	require.Len(t, attachments, 1)

	seenIDs := make(map[uuid.UUID]bool)

	for _, block := range note.Blocks {
		assert.NotEqual(t, uuid.Nil, block.ID)
		assert.NotEqual(t, sourceBlockID, block.ID)
		assert.False(t, seenIDs[block.ID])

		seenIDs[block.ID] = true
	}

	assert.JSONEq(t,
		`{"type":"heading","text":"Heading"}`,
		string(note.Blocks[0].Content),
	)

	assert.JSONEq(t,
		`{"type":"checklist","text":"Task","checked":true}`,
		string(note.Blocks[1].Content),
	)

	assert.JSONEq(t,
		`{"type":"table","rows":[["A","B"],["1","2"]]}`,
		string(note.Blocks[2].Content),
	)

	assert.JSONEq(t,
		`{"type":"code","text":"fmt.Println(1)","language":"go"}`,
		string(note.Blocks[3].Content),
	)

	attachment := attachments[0]

	assert.Equal(t, sourceAttachmentID, attachment.sourceID)
	assert.NotEqual(t, uuid.Nil, attachment.target.ID)
	assert.NotEqual(t, sourceAttachmentID, attachment.target.ID)
	assert.Equal(t, note.Blocks[4].ID, attachment.target.BlockID)
	assert.Equal(t, 4, attachment.blockIndex)

	assert.JSONEq(t,
		fmt.Sprintf(
			`{"type":"file","text":"Document","attachmentId":%q,"url":%q}`,
			attachment.target.ID.String(),
			"/api/attachments/"+attachment.target.ID.String(),
		),
		string(note.Blocks[4].Content),
	)

	assert.JSONEq(t,
		`{"type":"text","text":"Unavailable image"}`,
		string(note.Blocks[5].Content),
	)
}

func TestPrepareSharedNoteCopyValidation(t *testing.T) {
	tooManyFiles := make([]sharedCopyBlock, maxSharedCopyFiles+1)

	for i := range tooManyFiles {
		tooManyFiles[i] = sharedCopyBlock{
			Type:         "file",
			AttachmentID: uuid.NewV4().String(),
		}
	}

	tests := []struct {
		name   string
		blocks []sharedCopyBlock
		code   codes.Code
	}{
		{
			name: "invalid attachment ID",
			blocks: []sharedCopyBlock{
				{
					Type:         "file",
					AttachmentID: "invalid",
				},
			},
			code: codes.InvalidArgument,
		},
		{
			name: "invalid table",
			blocks: []sharedCopyBlock{
				{
					Type: "table",
					Rows: json.RawMessage(`[["A"],["B","C"]]`),
				},
			},
			code: codes.InvalidArgument,
		},
		{
			name: "invalid code language",
			blocks: []sharedCopyBlock{
				{
					Type:     "code",
					Text:     "print(1)",
					Language: "invalid language",
				},
			},
			code: codes.InvalidArgument,
		},
		{
			name:   "too many blocks",
			blocks: make([]sharedCopyBlock, maxSharedCopyBlocks+1),
			code:   codes.ResourceExhausted,
		},
		{
			name:   "too many attachments",
			blocks: tooManyFiles,
			code:   codes.ResourceExhausted,
		},
		{
			name: "block is too large",
			blocks: []sharedCopyBlock{
				{
					Type: "text",
					Text: strings.Repeat(
						"a",
						notes.MaxOperationContentBytes+1,
					),
				},
			},
			code: codes.ResourceExhausted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := json.Marshal(sharedCopySource{
				Title:  "Shared note",
				Blocks: tt.blocks,
			})
			require.NoError(t, err)

			_, _, err = prepareSharedNoteCopy(body, uuid.NewV4())

			require.Error(t, err)
			assert.Equal(t, tt.code, status.Code(err))
		})
	}
}

func TestPrepareSharedNoteCopyTotalContentLimit(t *testing.T) {
	text := strings.Repeat(
		"a",
		notes.MaxOperationContentBytes-100,
	)

	body, err := json.Marshal(sharedCopySource{
		Blocks: []sharedCopyBlock{
			{Type: "text", Text: text},
			{Type: "text", Text: text},
			{Type: "text", Text: text},
		},
	})
	require.NoError(t, err)

	_, _, err = prepareSharedNoteCopy(body, uuid.NewV4())

	assert.Equal(t, codes.ResourceExhausted, status.Code(err))
}

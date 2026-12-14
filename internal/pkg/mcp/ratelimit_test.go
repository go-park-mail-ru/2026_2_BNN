package mcp

import (
	"testing"

	"bnn/internal/models"

	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

func TestRateLimit(t *testing.T) {
	m := &recordingMetrics{}
	session, _, tagsUC, userID := newSessionWithMetrics(t, m)
	tagsUC.EXPECT().ListTags(gomock.Any(), userID).Return([]models.Tag{}, nil).AnyTimes()

	for range toolCallsBurst {
		_, isErr := callTool(t, session, "list_tags", nil)
		assert.False(t, isErr)
	}

	var text string
	var isErr bool
	for range 5 {
		text, isErr = callTool(t, session, "list_tags", nil)
		if isErr {
			break
		}
	}
	assert.True(t, isErr)
	assert.Equal(t, "слишком много вызовов подряд: подожди 1 с и повтори", text)
	assert.Equal(t, 1, m.limitedCount())

	for _, call := range m.recorded() {
		assert.Equal(t, toolCall{"list_tags", resultOK}, call)
	}

	_, err := session.ListTools(t.Context(), nil)
	assert.NoError(t, err)
}

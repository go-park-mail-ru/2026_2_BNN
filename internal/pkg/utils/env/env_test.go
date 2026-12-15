package env

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDuration(t *testing.T) {
	t.Setenv("BNN_TEST_DURATION", "")
	assert.Equal(t, time.Minute, Duration("BNN_TEST_DURATION", time.Minute))

	t.Setenv("BNN_TEST_DURATION", "90m")
	assert.Equal(t, 90*time.Minute, Duration("BNN_TEST_DURATION", time.Minute))
}

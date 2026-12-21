package metrics

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestAssistantMetrics(t *testing.T) {
	m := NewAssistant(prometheus.NewRegistry())

	m.ObserveRequest("openai", "ok", time.Second)
	m.ObserveRequest("openai", "ok", time.Second)
	m.ObserveRequest("deepseek", "key_invalid", time.Second)
	assert.Equal(t, 2.0, testutil.ToFloat64(m.requests.WithLabelValues("openai", "ok")))
	assert.Equal(t, 1.0, testutil.ToFloat64(m.requests.WithLabelValues("deepseek", "key_invalid")))
	assert.Equal(t, 2, testutil.CollectAndCount(m.duration))

	m.ObserveToolCall("get_note", "ok")
	m.ObserveToolCall("get_note", "error")
	assert.Equal(t, 1.0, testutil.ToFloat64(m.toolCalls.WithLabelValues("get_note", "ok")))
	assert.Equal(t, 1.0, testutil.ToFloat64(m.toolCalls.WithLabelValues("get_note", "error")))

	m.ObserveRounds(3)
	assert.Equal(t, 1, testutil.CollectAndCount(m.rounds))

	m.ObserveRejected("chat_busy")
	assert.Equal(t, 1.0, testutil.ToFloat64(m.rejected.WithLabelValues("chat_busy")))
}

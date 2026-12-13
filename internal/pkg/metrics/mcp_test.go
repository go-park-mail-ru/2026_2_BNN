package metrics

import (
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

func TestMCPMetrics(t *testing.T) {
	m := NewMCP(prometheus.NewRegistry())

	m.ObserveToolCall("get_note", "ok", time.Millisecond)
	m.ObserveToolCall("get_note", "ok", time.Millisecond)
	m.ObserveToolCall("get_note", "error", time.Millisecond)

	assert.Equal(t, 2.0, testutil.ToFloat64(m.calls.WithLabelValues("get_note", "ok")))
	assert.Equal(t, 1.0, testutil.ToFloat64(m.calls.WithLabelValues("get_note", "error")))
	assert.Equal(t, 1, testutil.CollectAndCount(m.duration))

	m.ObserveRateLimited()
	assert.Equal(t, 1.0, testutil.ToFloat64(m.limited))
}

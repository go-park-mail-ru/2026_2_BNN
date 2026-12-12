package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

type MCP interface {
	ObserveToolCall(tool, result string, duration time.Duration)
}

type MCPMetrics struct {
	calls    *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

func NewMCP(registerer prometheus.Registerer) *MCPMetrics {
	m := &MCPMetrics{
		calls: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "mcp_tool_calls_total",
			Help: "Number of MCP tool calls by tool and result",
		}, []string{"tool", "result"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "mcp_tool_call_duration_seconds",
			Help:    "MCP tool call duration",
			Buckets: prometheus.DefBuckets,
		}, []string{"tool"}),
	}

	registerer.MustRegister(m.calls, m.duration)
	return m
}

func (m *MCPMetrics) ObserveToolCall(tool, result string, duration time.Duration) {
	m.calls.WithLabelValues(tool, result).Inc()
	m.duration.WithLabelValues(tool).Observe(duration.Seconds())
}

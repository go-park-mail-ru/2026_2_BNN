package mcp

import (
	"sync"
	"time"
)

type toolCall struct{ tool, result string }

// recordingMetrics запоминает вызовы инструментов вместо Prometheus.
type recordingMetrics struct {
	mu    sync.Mutex
	calls []toolCall
}

func (m *recordingMetrics) ObserveToolCall(tool, result string, _ time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, toolCall{tool, result})
}

func (m *recordingMetrics) recorded() []toolCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]toolCall(nil), m.calls...)
}

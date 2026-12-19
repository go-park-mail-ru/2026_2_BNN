package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

type Assistant interface {
	ObserveRequest(provider, result string, duration time.Duration)
	ObserveToolCall(tool, result string)
	ObserveRounds(rounds int)
	ObserveRejected(reason string)
}

type AssistantMetrics struct {
	requests  *prometheus.CounterVec
	duration  *prometheus.HistogramVec
	toolCalls *prometheus.CounterVec
	rounds    prometheus.Histogram
	rejected  *prometheus.CounterVec
}

func NewAssistant(registerer prometheus.Registerer) *AssistantMetrics {
	m := &AssistantMetrics{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ai_requests_total",
			Help: "Number of requests to AI providers by provider and result",
		}, []string{"provider", "result"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "ai_request_duration_seconds",
			Help:    "Duration of requests to AI providers",
			Buckets: []float64{0.5, 1, 2, 5, 10, 20, 30, 60, 120},
		}, []string{"provider"}),
		toolCalls: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ai_tool_calls_total",
			Help: "Number of tool calls made by the AI chat by tool and result",
		}, []string{"tool", "result"}),
		rounds: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "ai_answer_rounds",
			Help:    "Number of model requests needed for one answer",
			Buckets: prometheus.LinearBuckets(1, 1, 10),
		}),
		rejected: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ai_rejected_total",
			Help: "Number of AI chat messages rejected before reaching the model by reason",
		}, []string{"reason"}),
	}

	registerer.MustRegister(m.requests, m.duration, m.toolCalls, m.rounds, m.rejected)
	return m
}

func (m *AssistantMetrics) ObserveRequest(provider, result string, duration time.Duration) {
	m.requests.WithLabelValues(provider, result).Inc()
	m.duration.WithLabelValues(provider).Observe(duration.Seconds())
}

func (m *AssistantMetrics) ObserveToolCall(tool, result string) {
	m.toolCalls.WithLabelValues(tool, result).Inc()
}

func (m *AssistantMetrics) ObserveRounds(rounds int) {
	m.rounds.Observe(float64(rounds))
}

func (m *AssistantMetrics) ObserveRejected(reason string) {
	m.rejected.WithLabelValues(reason).Inc()
}

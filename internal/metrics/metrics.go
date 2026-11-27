package metrics

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	WSConnections = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "gateway_ws_connections_active",
		Help: "Number of active WebSocket connections",
	})

	WSMessagesTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_ws_messages_total",
		Help: "Total WebSocket messages processed",
	}, []string{"direction", "type"})

	WSMessageLatency = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "gateway_ws_message_duration_seconds",
		Help:    "WebSocket message processing latency in seconds",
		Buckets: []float64{.001, .005, .01, .025, .05, .1, .25},
	}, []string{"type"})

	HTTPRequestsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "api_http_requests_total",
		Help: "Total HTTP requests handled by Core API",
	}, []string{"method", "path", "status"})

	HTTPRequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "api_http_request_duration_seconds",
		Help:    "HTTP request duration in seconds",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "path"})

	NATSMessagesConsumed = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "nats_messages_consumed_total",
		Help: "Total chat messages persisted from JetStream",
	})
)

func init() {
	prometheus.MustRegister(
		WSConnections,
		WSMessagesTotal,
		WSMessageLatency,
		HTTPRequestsTotal,
		HTTPRequestDuration,
		NATSMessagesConsumed,
	)
}

// Handler returns the Prometheus /metrics HTTP handler.
func Handler() http.Handler {
	return promhttp.Handler()
}

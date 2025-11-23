package middleware

import (
	"context"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc"
)

var (
	// Метрики для gRPC запросов
	grpcRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "grpc_requests_total",
		Help: "Total number of gRPC requests",
	}, []string{"method", "status"})

	grpcRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "grpc_request_duration_seconds",
		Help:    "Duration of gRPC requests",
		Buckets: prometheus.DefBuckets,
	}, []string{"method"})

	// Метрика для времени получения лайков из Redis
	redisLikesDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "redis_likes_duration_seconds",
		Help:    "Time taken to get likes from Redis",
		Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1}, // В секундах
	}, []string{"operation"})
)

func PrometheusHandler() http.Handler {
	return promhttp.Handler()
}

// Собираем метрики gRPC запросов
func MetricsInterceptor(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
	start := time.Now()

	resp, err := handler(ctx, req)

	duration := time.Since(start).Seconds()
	status := "success"
	if err != nil {
		status = "error"
	}

	grpcRequestsTotal.WithLabelValues(info.FullMethod, status).Inc()
	grpcRequestDuration.WithLabelValues(info.FullMethod).Observe(duration)

	return resp, err
}

// Измеряеем время операций с лайками в Redis
func ObserveRedisLikesDuration(operation string, duration time.Duration) {
	redisLikesDuration.WithLabelValues(operation).Observe(duration.Seconds())
}

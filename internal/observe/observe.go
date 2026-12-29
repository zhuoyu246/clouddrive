// Copyright (c) 2026 Zhuo Yu (zhuoyu246). All rights reserved.

package observe

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

var requests = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "clouddrive_http_requests_total", Help: "HTTP requests by route and status."}, []string{"method", "route", "status"})
var latency = prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "clouddrive_http_duration_seconds", Help: "HTTP request latency."}, []string{"method", "route"})
var rpcCalls = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "clouddrive_rpc_calls_total", Help: "RPC calls by role and result."}, []string{"role", "result"})

func init()                 { prometheus.MustRegister(requests, latency, rpcCalls) }
func Metrics() http.Handler { return promhttp.Handler() }
func RPC(role string, err error) {
	result := "ok"
	if err != nil {
		result = "error"
	}
	rpcCalls.WithLabelValues(role, result).Inc()
}
func HTTP() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		ctx := otel.GetTextMapPropagator().Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))
		ctx, span := otel.Tracer("clouddrive/http").Start(ctx, "HTTP "+c.Request.Method)
		defer span.End()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		elapsed := time.Since(start)
		span.SetAttributes(attribute.String("http.route", route), attribute.Int("http.response.status_code", c.Writer.Status()))
		requests.WithLabelValues(c.Request.Method, route, strconv.Itoa(c.Writer.Status())).Inc()
		latency.WithLabelValues(c.Request.Method, route).Observe(elapsed.Seconds())
		slog.Info("http request", "method", c.Request.Method, "route", route, "status", c.Writer.Status(), "duration_ms", elapsed.Milliseconds(), "trace_id", span.SpanContext().TraceID().String())
	}
}

// InitTracing enables OTLP export when an endpoint is configured.
func InitTracing(ctx context.Context, role string) (func(context.Context) error, error) {
	otel.SetTextMapPropagator(propagation.TraceContext{})
	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if endpoint == "" {
		return func(context.Context) error { return nil }, nil
	}
	opts := []otlptracegrpc.Option{otlptracegrpc.WithEndpointURL(endpoint)}
	if os.Getenv("OTEL_INSECURE") == "true" {
		opts = append(opts, otlptracegrpc.WithInsecure())
	}
	exp, err := otlptracegrpc.New(ctx, opts...)
	if err != nil {
		return nil, err
	}
	ratio := 0.1
	if raw := os.Getenv("OTEL_SAMPLE_RATIO"); raw != "" {
		parsed, e := strconv.ParseFloat(raw, 64)
		if e != nil || parsed < 0 || parsed > 1 {
			return nil, fmt.Errorf("invalid OTEL_SAMPLE_RATIO")
		}
		ratio = parsed
	}
	provider := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))), sdktrace.WithBatcher(exp), sdktrace.WithResource(resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName("clouddrive."+role))))
	otel.SetTracerProvider(provider)
	return provider.Shutdown, nil
}

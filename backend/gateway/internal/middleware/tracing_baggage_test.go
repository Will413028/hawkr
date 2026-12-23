package middleware

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/baggage"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func setupTracingTest(t *testing.T) *tracetest.InMemoryExporter {
	t.Helper()
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	prevTracer := tracer
	tracer = tp.Tracer("tracing-test")
	prevProp := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	t.Cleanup(func() {
		tracer = prevTracer
		otel.SetTextMapPropagator(prevProp)
		_ = tp.Shutdown(context.Background())
	})
	return exporter
}

const testTraceParent = "00-0102030405060708090a0b0c0d0e0f10-0102030405060708-01"

func TestTracingMiddleware_DropsBrowserBaggage_KeepsRemoteParent(t *testing.T) {
	setupTracingTest(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(TracingMiddleware())
	var gotBaggage baggage.Baggage
	var gotSpan trace.SpanContext
	r.GET("/api/v1/foo", func(c *gin.Context) {
		gotBaggage = baggage.FromContext(c.Request.Context())
		gotSpan = trace.SpanContextFromContext(c.Request.Context())
		c.Status(200)
	})

	req := httptest.NewRequest("GET", "/api/v1/foo", nil)
	req.Header.Set("traceparent", testTraceParent)
	req.Header.Set("baggage", "attack=injected,pii=email%40example.com")
	r.ServeHTTP(httptest.NewRecorder(), req)

	if gotBaggage.Len() != 0 {
		t.Fatalf("browser baggage 洩入 request context: %v", gotBaggage.Members())
	}
	if got := gotSpan.TraceID().String(); got != "0102030405060708090a0b0c0d0e0f10" {
		t.Fatalf("remote parent 續鏈被破壞: trace ID = %s", got)
	}
}

func TestTracingMiddleware_StripsBaggageHeaderForDownstreamProxies(t *testing.T) {
	setupTracingTest(t)
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(TracingMiddleware())
	var gotHeader []string
	r.GET("/api/v1/foo", func(c *gin.Context) {
		gotHeader = c.Request.Header.Values("baggage")
		c.Status(200)
	})

	req := httptest.NewRequest("GET", "/api/v1/foo", nil)
	req.Header.Set("traceparent", testTraceParent)
	req.Header.Set("baggage", "attack=injected")
	r.ServeHTTP(httptest.NewRecorder(), req)

	if len(gotHeader) != 0 {
		t.Fatalf("baggage header 未在 trust boundary 移除，會被 HTTP reverse proxy 原樣透傳: %v", gotHeader)
	}
}

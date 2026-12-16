package httpclient_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/httpclient"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestNewProducesClientSpan(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { _ = tp.Shutdown(t.Context()) })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	resp, err := httpclient.New().Get(srv.URL)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatalf("Body.Close: %v", err)
	}

	spans := exporter.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("span count = %d, want 1", len(spans))
	}
	if spans[0].SpanKind != trace.SpanKindClient {
		t.Errorf("SpanKind = %v, want Client", spans[0].SpanKind)
	}
}

func TestWithCheckRedirectApplies(t *testing.T) {
	sentinel := http.ErrUseLastResponse
	c := httpclient.New(httpclient.WithCheckRedirect(func(*http.Request, []*http.Request) error {
		return sentinel
	}))
	if c.CheckRedirect == nil {
		t.Fatal("CheckRedirect is nil")
	}
	if got := c.CheckRedirect(nil, nil); !errors.Is(got, sentinel) {
		t.Errorf("CheckRedirect returned %v, want sentinel", got)
	}
}

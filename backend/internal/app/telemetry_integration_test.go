//go:build integration

package app

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestWorkerSendsQueueMetricsWhenItStops(t *testing.T) {
	var mu sync.Mutex
	var received []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/v1/metrics" {
			received = append(received, body...)
		}
	}))
	defer srv.Close()
	options := builderTestOptions(t, map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": srv.URL})
	app, err := buildWorkerApp(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}

	app.cleanup()

	mu.Lock()
	defer mu.Unlock()
	for _, name := range []string{"hawkr.jobs.discarded", "hawkr.jobs.retryable", "hawkr.jobs.oldest_available.age"} {
		if !bytes.Contains(received, []byte(name)) {
			t.Errorf("收集器沒收到 %s", name)
		}
	}
}

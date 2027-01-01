package telemetry_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/telemetry"
)

type collector struct {
	mu     sync.Mutex
	bodies map[string][]byte
}

func (c *collector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bodies[r.URL.Path] = append(c.bodies[r.URL.Path], body...)
}

func (c *collector) body(path string) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bodies[path]
}

func readConfig(t *testing.T, endpoint string, dev bool) (telemetry.Config, error) {
	t.Helper()
	e := config.FromMap(map[string]string{telemetry.EndpointVar: endpoint})
	cfg := telemetry.ReadConfig(e, dev)
	return cfg, e.Err()
}

func TestReadConfig(t *testing.T) {
	for name, tc := range map[string]struct {
		endpoint string
		dev      bool
		ok       bool
	}{
		"dev 可以省略":     {dev: true, ok: true},
		"沒開 dev 缺少要失敗": {},
		"http":         {endpoint: "http://alloy:4318", ok: true},
		"https 帶路徑":    {endpoint: "https://collector.example/otlp", ok: true},
		"dev 也不接受壞值":   {endpoint: "alloy:4318", dev: true},
		"只有主機":         {endpoint: "alloy"},
		"不是 http":      {endpoint: "grpc://alloy:4317"},
		"沒有主機":         {endpoint: "http://:4318"},
		"帶 query":      {endpoint: "http://alloy:4318?a=1"},
		"帶 fragment":   {endpoint: "http://alloy:4318#a"},
		"解析不了的 URL":    {endpoint: "http://[::1"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := readConfig(t, tc.endpoint, tc.dev)
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v，預期通過 = %v", err, tc.ok)
			}
			if err != nil && !strings.Contains(err.Error(), telemetry.EndpointVar) {
				t.Errorf("錯誤沒指出變數：%v", err)
			}
		})
	}
}

func open(t *testing.T, endpoint string, log *slog.Logger) *telemetry.Providers {
	t.Helper()
	cfg, err := readConfig(t, endpoint, true)
	if err != nil {
		t.Fatal(err)
	}
	p, err := telemetry.Open(t.Context(), cfg, telemetry.RoleWorker, log)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func emit(t *testing.T, p *telemetry.Providers) {
	t.Helper()
	_, span := p.Tracer.Tracer("test").Start(t.Context(), "span-under-test")
	span.End()
	counter, err := p.Meter.Meter("test").Int64Counter("metric.under.test")
	if err != nil {
		t.Fatal(err)
	}
	counter.Add(t.Context(), 1)
}

func TestShutdownSendsWhatIsStillBuffered(t *testing.T) {
	c := &collector{bodies: map[string][]byte{}}
	srv := httptest.NewServer(c)
	defer srv.Close()
	p := open(t, srv.URL+"/base", slog.New(slog.DiscardHandler))
	emit(t, p)
	if got := c.body("/base/v1/traces"); got != nil {
		t.Fatalf("Shutdown 前就送出了，這個測試分不出 Shutdown 有沒有送完")
	}

	p.Shutdown(context.Background())

	if !bytes.Contains(c.body("/base/v1/metrics"), []byte(telemetry.ProcessUptime.Name)) {
		t.Errorf("沒收到 %s：閒置的程序要和停掉的程序分得出來", telemetry.ProcessUptime.Name)
	}
	for path, want := range map[string]string{"/base/v1/traces": "span-under-test", "/base/v1/metrics": "metric.under.test"} {
		body := c.body(path)
		for _, s := range []string{want, "service.namespace", "service.name", "hawkr-worker", "service.instance.id"} {
			if !bytes.Contains(body, []byte(s)) {
				t.Errorf("%s 沒收到 %q", path, s)
			}
		}
	}
}

func TestShutdownIsBoundedAndOnlyLogsWhenTheEndpointIsDown(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	var out bytes.Buffer
	p := open(t, srv.URL, slog.New(slog.NewTextHandler(&out, nil)))
	emit(t, p)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	done := make(chan struct{})
	go func() {
		p.Shutdown(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Shutdown 沒有照 ctx 的時限返回")
	}
	if !strings.Contains(out.String(), "telemetry.") {
		t.Errorf("送出失敗沒有記 log：%q", out.String())
	}
}

func TestDevWithoutEndpointStillCreatesTraceIDs(t *testing.T) {
	p := open(t, "", slog.New(slog.DiscardHandler))
	defer p.Shutdown(context.Background())
	_, span := p.Tracer.Tracer("test").Start(t.Context(), "x")
	defer span.End()
	if !span.SpanContext().HasTraceID() {
		t.Fatal("沒有 trace id")
	}
	counter, err := p.Meter.Meter("test").Int64Counter("x")
	if err != nil {
		t.Fatal(err)
	}
	if counter.Enabled(t.Context()) {
		t.Fatal("沒設端點時指標不該被收集")
	}
}
